package openai

import (
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func OpenaiRealtimeHandler(c *gin.Context, info *relaycommon.RelayInfo) (*types.NewAPIError, *dto.RealtimeUsage) {
	if info == nil || info.ClientWs == nil || info.TargetWs == nil {
		return types.NewError(fmt.Errorf("invalid websocket connection"), types.ErrorCodeBadResponse), nil
	}

	info.IsStream = true
	clientConn := info.ClientWs
	targetConn := info.TargetWs
	maxMB := constant.MaxRequestBodyMB
	if maxMB <= 0 {
		maxMB = 128
	}
	clientConn.SetReadLimit(int64(maxMB) << 20)
	targetLimit := int64(helper.DefaultMaxScannerBufferSize)
	if constant.StreamScannerMaxBufferMB > 0 {
		targetLimit = int64(constant.StreamScannerMaxBufferMB) << 20
	}
	targetConn.SetReadLimit(targetLimit)

	done := make(chan struct{}, 2)
	errChan := make(chan error, 1)
	reportError := func(err error) {
		select {
		case errChan <- err:
		default:
		}
	}
	subsite, _ := model.GetSubsiteRequest(c.Request.Context())
	clientIP := net.ParseIP(c.ClientIP())
	var authMu sync.Mutex
	var lastAuthCheck time.Time
	authorized := func(force bool) bool {
		if subsite.Site == nil {
			return true
		}
		authMu.Lock()
		defer authMu.Unlock()
		if !force && time.Since(lastAuthCheck) < time.Second {
			return true
		}
		if !subsiteRealtimeAuthorized(c, info, subsite, clientIP) {
			lastAuthCheck = time.Time{}
			return false
		}
		lastAuthCheck = time.Now()
		return true
	}

	usage := &dto.RealtimeUsage{}
	localUsage := &dto.RealtimeUsage{}
	sumUsage := &dto.RealtimeUsage{}

	// The request plugins answer the client and cancel upstream responses
	// from either reader, so each socket takes one writer at a time.
	var clientWriteMu, targetWriteMu sync.Mutex
	var usageMu sync.Mutex
	writeClient := func(message []byte) error {
		clientWriteMu.Lock()
		defer clientWriteMu.Unlock()
		return helper.WssString(c, clientConn, string(message))
	}
	writeTarget := func(message []byte) error {
		targetWriteMu.Lock()
		defer targetWriteMu.Unlock()
		return helper.WssString(c, targetConn, string(message))
	}
	stopForQuota := func() {
		clientWriteMu.Lock()
		defer clientWriteMu.Unlock()
		helper.WssError(c, clientConn, types.OpenAIError{
			Message: "Subsite realtime quota is insufficient",
			Type:    "insufficient_quota",
			Code:    "insufficient_user_quota",
		})
	}
	plugins := requestplugin.NewRealtime(c, info, func(message []byte) {
		if err := writeClient(message); err != nil {
			reportError(fmt.Errorf("error writing to client: %v", err))
		}
	}, func(message []byte) {
		if err := writeTarget(message); err != nil {
			reportError(fmt.Errorf("error writing to target: %v", err))
		}
	})
	if plugins != nil {
		// The consume log reads what the plugins did once the session ends.
		defer plugins.Close(info)
	}

	gopool.Go(func() {
		defer func() { done <- struct{}{} }()
		defer func() {
			if r := recover(); r != nil {
				reportError(fmt.Errorf("panic in client reader: %v", r))
			}
		}()
		for {
			select {
			case <-c.Done():
				return
			default:
				_, message, err := clientConn.ReadMessage()
				if err != nil {
					if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
						reportError(fmt.Errorf("error reading from client: %v", err))
					}
					return
				}

				realtimeEvent := &dto.RealtimeEvent{}
				err = common.Unmarshal(message, realtimeEvent)
				if err != nil {
					reportError(fmt.Errorf("error unmarshalling message: %v", err))
					return
				}
				if !authorized(realtimeEvent.Type == dto.RealtimeEventTypeResponseCreate) {
					reportError(fmt.Errorf("subsite realtime access is unavailable"))
					return
				}
				if plugins != nil {
					patched, dropped := plugins.ClientEvent(realtimeEvent.Type, message)
					if dropped {
						continue
					}
					if patched != nil {
						message, realtimeEvent = patched, &dto.RealtimeEvent{}
						if err = common.Unmarshal(message, realtimeEvent); err != nil {
							reportError(fmt.Errorf("error unmarshalling message: %v", err))
							return
						}
					}
				}

				usageMu.Lock()
				if realtimeEvent.Type == dto.RealtimeEventTypeSessionUpdate {
					if realtimeEvent.Session != nil {
						if realtimeEvent.Session.Tools != nil {
							info.RealtimeTools = realtimeEvent.Session.Tools
						}
					}
				}

				textToken, audioToken, err := service.CountTokenRealtime(info, *realtimeEvent, info.UpstreamModelName)
				if err != nil {
					usageMu.Unlock()
					reportError(fmt.Errorf("error counting text token: %v", err))
					return
				}
				logger.LogInfo(c, common.LogText("type: %s, textToken: %d, audioToken: %d", realtimeEvent.Type, textToken, audioToken))
				localUsage.TotalTokens += textToken + audioToken
				localUsage.InputTokens += textToken + audioToken
				localUsage.InputTokenDetails.TextTokens += textToken
				localUsage.InputTokenDetails.AudioTokens += audioToken
				if info.SubsiteID > 0 && (textToken > 0 || audioToken > 0 || realtimeEvent.Type == dto.RealtimeEventTypeResponseCreate) {
					err = service.ReserveSubsiteRealtimeUsage(info, localUsage)
					if err != nil {
						// 此事件尚未发往上游，不计入会话的最终用量。
						localUsage.TotalTokens -= textToken + audioToken
						localUsage.InputTokens -= textToken + audioToken
						localUsage.InputTokenDetails.TextTokens -= textToken
						localUsage.InputTokenDetails.AudioTokens -= audioToken
					}
				}
				usageMu.Unlock()
				if err != nil {
					stopForQuota()
					reportError(err)
					return
				}

				err = writeTarget(message)
				if err != nil {
					reportError(fmt.Errorf("error writing to target: %v", err))
					return
				}

			}
		}
	})

	gopool.Go(func() {
		defer func() { done <- struct{}{} }()
		defer func() {
			if r := recover(); r != nil {
				reportError(fmt.Errorf("panic in target reader: %v", r))
			}
		}()
		for {
			select {
			case <-c.Done():
				return
			default:
				_, message, err := targetConn.ReadMessage()
				if err != nil {
					if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
						reportError(fmt.Errorf("error reading from target: %v", err))
					}
					return
				}
				info.SetFirstResponseTime()
				realtimeEvent := &dto.RealtimeEvent{}
				err = common.Unmarshal(message, realtimeEvent)
				if err != nil {
					reportError(fmt.Errorf("error unmarshalling message: %v", err))
					return
				}

				// quota is what a response.done was charged.
				quota := 0
				usageMu.Lock()
				if realtimeEvent.Type == dto.RealtimeEventTypeResponseDone {
					var realtimeUsage *dto.RealtimeUsage
					if realtimeEvent.Response != nil {
						realtimeUsage = realtimeEvent.Response.Usage
					}
					if realtimeUsage != nil {
						usage.TotalTokens += realtimeUsage.TotalTokens
						usage.InputTokens += realtimeUsage.InputTokens
						usage.OutputTokens += realtimeUsage.OutputTokens
						usage.InputTokenDetails.AudioTokens += realtimeUsage.InputTokenDetails.AudioTokens
						usage.InputTokenDetails.CachedTokens += realtimeUsage.InputTokenDetails.CachedTokens
						usage.InputTokenDetails.TextTokens += realtimeUsage.InputTokenDetails.TextTokens
						usage.OutputTokenDetails.AudioTokens += realtimeUsage.OutputTokenDetails.AudioTokens
						usage.OutputTokenDetails.TextTokens += realtimeUsage.OutputTokenDetails.TextTokens
						quota, err = preConsumeUsage(c, info, usage, sumUsage)
						// 已计入会话，结尾不能再次累计同一笔。
						usage = &dto.RealtimeUsage{}
						localUsage = &dto.RealtimeUsage{}
						if err != nil {
							usageMu.Unlock()
							if info.SubsiteID > 0 {
								stopForQuota()
							}
							reportError(fmt.Errorf("error consume usage: %v", err))
							return
						}
					} else {
						textToken, audioToken, err := service.CountTokenRealtime(info, *realtimeEvent, info.UpstreamModelName)
						if err != nil {
							usageMu.Unlock()
							reportError(fmt.Errorf("error counting text token: %v", err))
							return
						}
						logger.LogInfo(c, common.LogText("type: %s, textToken: %d, audioToken: %d", realtimeEvent.Type, textToken, audioToken))
						localUsage.TotalTokens += textToken + audioToken
						info.IsFirstRequest = false
						localUsage.InputTokens += textToken + audioToken
						localUsage.InputTokenDetails.TextTokens += textToken
						localUsage.InputTokenDetails.AudioTokens += audioToken
						quota, err = preConsumeUsage(c, info, localUsage, sumUsage)
						localUsage = &dto.RealtimeUsage{}
						if err != nil {
							usageMu.Unlock()
							if info.SubsiteID > 0 {
								stopForQuota()
							}
							reportError(fmt.Errorf("error consume usage: %v", err))
							return
						}
						// print now usage
					}
					logger.LogInfo(c, common.LogText("realtime streaming sumUsage: %v", sumUsage))
					logger.LogInfo(c, common.LogText("realtime streaming localUsage: %v", localUsage))
					logger.LogInfo(c, common.LogText("realtime streaming localUsage: %v", localUsage))

				} else if realtimeEvent.Type == dto.RealtimeEventTypeSessionUpdated || realtimeEvent.Type == dto.RealtimeEventTypeSessionCreated {
					realtimeSession := realtimeEvent.Session
					if realtimeSession != nil {
						// update audio format
						info.InputAudioFormat = common.GetStringIfEmpty(realtimeSession.InputAudioFormat, info.InputAudioFormat)
						info.OutputAudioFormat = common.GetStringIfEmpty(realtimeSession.OutputAudioFormat, info.OutputAudioFormat)
					}
				} else {
					billingEvent := *realtimeEvent
					if info.SubsiteID > 0 {
						switch billingEvent.Type {
						case "response.output_audio.delta":
							billingEvent.Type = dto.RealtimeEventResponseAudioDelta
						case "response.text.delta", "response.output_text.delta", "response.output_audio_transcript.delta":
							billingEvent.Type = dto.RealtimeEventResponseAudioTranscriptionDelta
						}
					}
					textToken, audioToken, err := service.CountTokenRealtime(info, billingEvent, info.UpstreamModelName)
					if err != nil {
						usageMu.Unlock()
						reportError(fmt.Errorf("error counting text token: %v", err))
						return
					}
					logger.LogInfo(c, common.LogText("type: %s, textToken: %d, audioToken: %d", realtimeEvent.Type, textToken, audioToken))
					localUsage.TotalTokens += textToken + audioToken
					localUsage.OutputTokens += textToken + audioToken
					localUsage.OutputTokenDetails.TextTokens += textToken
					localUsage.OutputTokenDetails.AudioTokens += audioToken
					if info.SubsiteID > 0 && (textToken > 0 || audioToken > 0 || strings.HasPrefix(realtimeEvent.Type, "response.")) {
						if err := service.ReserveSubsiteRealtimeUsage(info, localUsage); err != nil {
							usageMu.Unlock()
							stopForQuota()
							reportError(err)
							return
						}
					}
				}
				usageMu.Unlock()

				// 服务端语音检测也能发起响应，即使客户端没有发送 response.create。
				if !authorized(realtimeEvent.Type == "response.created") {
					reportError(fmt.Errorf("subsite realtime access is unavailable"))
					return
				}

				if plugins != nil {
					var responseUsage *dto.RealtimeUsage
					if realtimeEvent.Response != nil {
						responseUsage = realtimeEvent.Response.Usage
					}
					plugins.ServerEvent(realtimeEvent.Type, message, responseUsage, quota)
				} else if err = writeClient(message); err != nil {
					reportError(fmt.Errorf("error writing to client: %v", err))
					return
				}

			}
		}
	})

	readersDone := 0
	select {
	case <-done:
		readersDone++
	case err := <-errChan:
		//return service.OpenAIErrorWrapper(err, "realtime_error", http.StatusInternalServerError), nil
		logger.LogError(c, common.LogText("realtime error: %s", err.Error()))
	case <-c.Done():
	}
	_ = targetConn.Close()
	_ = clientConn.Close()
	for ; readersDone < 2; readersDone++ {
		<-done
	}

	if usage.TotalTokens != 0 {
		_, _ = preConsumeUsage(c, info, usage, sumUsage)
	}

	if localUsage.TotalTokens != 0 {
		_, _ = preConsumeUsage(c, info, localUsage, sumUsage)
	}

	// check usage total tokens, if 0, use local usage

	return nil, sumUsage
}

func subsiteRealtimeAuthorized(c *gin.Context, info *relaycommon.RelayInfo, subsite model.SubsiteRequest, clientIP net.IP) bool {
	ctx := c.Request.Context()
	site, domain, err := model.ResolveSubsiteHost(ctx, subsite.Host)
	if err != nil || site.ID != info.SubsiteID || site.Status != model.SubsiteActive ||
		subsite.Domain == nil || domain.ID != subsite.Domain.ID {
		return false
	}
	token, err := model.GetTokenByIdsContext(ctx, info.TokenId, info.UserId)
	if err != nil || token.Key != info.TokenKey || token.SiteID != site.ID || token.TeamID != info.SubsiteTeamID ||
		token.Status != common.TokenStatusEnabled || token.ExpiredTime != -1 && token.ExpiredTime <= common.GetTimestamp() {
		return false
	}
	if allowIPs := token.GetIpLimits(); len(allowIPs) > 0 && (clientIP == nil || !common.IsIpInCIDRList(clientIP, allowIPs)) {
		return false
	}
	if token.IsModelLimitsEnabled() && !service.TokenModelLimitAllows(token.GetModelLimitsMap(), info.OriginModelName) {
		return false
	}
	if token.TeamID > 0 && model.ActiveSubsiteTeamMember(ctx, site.ID, info.UserId, token.TeamID) != nil {
		return false
	}
	var user model.User
	if err = model.DB.WithContext(ctx).Select("status", "home_site_id", "group").First(&user, info.UserId).Error; err != nil ||
		user.Status != common.UserStatusEnabled || user.HomeSiteID != site.ID {
		return false
	}
	tokenGroup := common.CurrentGroupName(token.Group)
	group := common.CurrentGroupName(info.UsingGroup)
	if tokenGroup != common.CurrentGroupName(info.TokenGroup) {
		return false
	}
	if tokenGroup == "" {
		tokenGroup = common.CurrentGroupName(user.Group)
	} else if !service.GroupInUserUsableGroups(user.Group, tokenGroup) {
		return false
	}
	if tokenGroup == "auto" {
		tokenGroups, err := token.GetAutoGroups()
		if err != nil {
			return false
		}
		autoGroups := service.GetUserAutoGroup(user.Group)
		if len(tokenGroups) > 0 {
			autoGroups = service.FilterUserTokenAutoGroups(user.Group, tokenGroups)
		}
		if !slices.ContainsFunc(autoGroups, func(name string) bool { return common.CurrentGroupName(name) == group }) {
			return false
		}
	} else if tokenGroup != group {
		return false
	}
	quotes, err := model.GetSubsiteQuotes(ctx, site.ID, info.UserId)
	quote, exists := quotes[group]
	return err == nil && exists && quote.GroupID == info.SubsiteQuote.GroupID
}

func preConsumeUsage(ctx *gin.Context, info *relaycommon.RelayInfo, usage *dto.RealtimeUsage, totalUsage *dto.RealtimeUsage) (int, error) {
	if usage == nil || totalUsage == nil {
		return 0, fmt.Errorf("invalid usage pointer")
	}

	totalUsage.TotalTokens += usage.TotalTokens
	totalUsage.InputTokens += usage.InputTokens
	totalUsage.OutputTokens += usage.OutputTokens
	totalUsage.InputTokenDetails.CachedTokens += usage.InputTokenDetails.CachedTokens
	totalUsage.InputTokenDetails.TextTokens += usage.InputTokenDetails.TextTokens
	totalUsage.InputTokenDetails.AudioTokens += usage.InputTokenDetails.AudioTokens
	totalUsage.OutputTokenDetails.TextTokens += usage.OutputTokenDetails.TextTokens
	totalUsage.OutputTokenDetails.AudioTokens += usage.OutputTokenDetails.AudioTokens
	// clear usage
	return service.PreWssConsumeQuota(ctx, info, usage)
}
