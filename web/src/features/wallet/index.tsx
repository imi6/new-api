/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { Navigate } from '@tanstack/react-router'
import { useState, useEffect, useCallback, useMemo, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { getSelf } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { AffiliateRebatePage } from './components/affiliate-rebate-page'
import { AffiliateRewardsCard } from './components/affiliate-rewards-card'
import { BillingHistoryCard } from './components/billing-history-card'
import { CreemConfirmDialog } from './components/dialogs/creem-confirm-dialog'
import { PaymentConfirmDialog } from './components/dialogs/payment-confirm-dialog'
import { TransferDialog } from './components/dialogs/transfer-dialog'
import { RechargeFormCard } from './components/recharge-form-card'
import { SubscriptionPlansCard } from './components/subscription-plans-card'
import { WalletStatsCard } from './components/wallet-stats-card'
import { DEFAULT_DISCOUNT_RATE, PAYMENT_TYPES } from './constants'
import {
  useTopupInfo,
  usePayment,
  useAffiliate,
  useRedemption,
  useCreemPayment,
  useWaffoPayment,
  useWaffoPancakePayment,
} from './hooks'
import {
  getDefaultPaymentType,
  getPaymentMinimum,
  getLowestTopupAmount,
  dispatchSelectedPayment,
  paymentMethodGateway,
} from './lib'
import type {
  UserWalletData,
  PaymentMethod,
  PresetAmount,
  CreemProduct,
  WaffoPayMethod,
} from './types'

interface WalletProps {
  initialShowHistory?: boolean
  initialPanel?: 'referral'
}

export function Wallet(props: WalletProps) {
  const { t } = useTranslation()
  const { status, loading, isPlaceholderData, error, refetch } = useStatus()
  const afterSalesOnly = useAuthStore(
    (s) => s.auth.user?.subsite_after_sales_only === true
  )
  const siteStatus = isPlaceholderData || error ? null : status
  const subsite = Boolean(siteStatus?.subsite_id)
  if (props.initialPanel === 'referral' && (subsite || afterSalesOnly)) {
    return <Navigate to='/referral' replace />
  }
  if (
    afterSalesOnly ||
    (subsite && siteStatus?.subsite_commerce_enabled !== true)
  ) {
    return (
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Wallet')}</SectionPageLayout.Title>
        <SectionPageLayout.Content>
          <BillingHistoryCard />
        </SectionPageLayout.Content>
      </SectionPageLayout>
    )
  }
  if (loading || isPlaceholderData) return <LoadingState />
  if (!siteStatus) return <ErrorState onRetry={() => void refetch()} />
  return (
    <FullWallet
      {...props}
      subsite={subsite}
      invoiceEnabled={subsite && siteStatus.invoice_enabled === true}
      platformReferral={!subsite}
      priceRatio={(siteStatus.price as number) || 1}
    />
  )
}

function FullWallet(
  props: WalletProps & {
    subsite: boolean
    invoiceEnabled: boolean
    platformReferral: boolean
    priceRatio: number
  }
) {
  const { t } = useTranslation()
  const [user, setUser] = useState<UserWalletData | null>(null)
  const [userLoading, setUserLoading] = useState(true)
  const [topupAmount, setTopupAmount] = useState(0)
  const [selectedPreset, setSelectedPreset] = useState<number | null>(null)
  const [selectedPaymentMethod, setSelectedPaymentMethod] =
    useState<PaymentMethod>()
  const [selectedWaffoMethodIndex, setSelectedWaffoMethodIndex] = useState<
    number | null
  >(null)
  const [paymentLoading, setPaymentLoading] = useState<string | null>(null)
  const [confirmDialogOpen, setConfirmDialogOpen] = useState(false)
  const [transferDialogOpen, setTransferDialogOpen] = useState(false)
  const [billingRefreshKey, setBillingRefreshKey] = useState(0)
  const billingHistoryRef = useRef<HTMLDivElement>(null)
  const historyFocusedRef = useRef(false)
  const [redemptionCode, setRedemptionCode] = useState('')
  const [creemDialogOpen, setCreemDialogOpen] = useState(false)
  const [selectedCreemProduct, setSelectedCreemProduct] =
    useState<CreemProduct | null>(null)

  const { currency } = useSystemConfig()
  const { topupInfo, presetAmounts, loading: topupLoading } = useTopupInfo()

  // Calculate effective exchange rate - when display type is USD, use rate of 1
  const effectiveUsdExchangeRate = useMemo(() => {
    return currency?.quotaDisplayType === 'USD'
      ? 1
      : currency?.usdExchangeRate || 1
  }, [currency?.quotaDisplayType, currency?.usdExchangeRate])
  const {
    amount: paymentAmount,
    calculating,
    processing,
    calculatePaymentAmount,
    processPayment,
  } = usePayment()
  const {
    affiliateLink,
    loading: affiliateLoading,
    transferQuota,
    transferring,
  } = useAffiliate(props.platformReferral)
  const { redeeming, redeemCode } = useRedemption()
  const { processing: creemProcessing, processCreemPayment } = useCreemPayment()
  const { processing: waffoProcessing, processWaffoPayment } = useWaffoPayment()
  const { processing: pancakeProcessing, processWaffoPancakePayment } =
    useWaffoPancakePayment()

  // Fetch and refresh user data
  const fetchUser = useCallback(async () => {
    try {
      setUserLoading(true)
      const response = await getSelf()
      if (response.success && response.data) {
        setUser(response.data as UserWalletData)
      }
    } catch (error) {
      // eslint-disable-next-line no-console
      console.error('Failed to fetch user data:', error)
    } finally {
      setUserLoading(false)
    }
  }, [])

  const refreshWallet = useCallback(async () => {
    await fetchUser()
    setBillingRefreshKey((current) => current + 1)
  }, [fetchUser])

  useEffect(() => {
    let cancelled = false
    queueMicrotask(() => {
      if (!cancelled) void fetchUser()
    })
    return () => {
      cancelled = true
    }
  }, [fetchUser])

  useEffect(() => {
    if (!props.initialShowHistory) return
    if (
      !topupLoading &&
      !userLoading &&
      !historyFocusedRef.current &&
      billingHistoryRef.current
    ) {
      historyFocusedRef.current = true
      billingHistoryRef.current.scrollIntoView({
        behavior: 'smooth',
        block: 'start',
      })
    }
    window.history.replaceState({}, '', window.location.pathname)
  }, [props.initialShowHistory, topupLoading, userLoading])

  // Initialize topup amount when topup info is loaded
  const topupAmountInitializedRef = useRef(false)
  useEffect(() => {
    if (topupInfo && !topupAmountInitializedRef.current) {
      topupAmountInitializedRef.current = true
      const minTopup = getLowestTopupAmount(topupInfo)
      setTopupAmount(minTopup)
      if (props.subsite && !topupInfo.enable_online_topup) return

      // Calculate the first available payment method for the minimum amount.
      const method = topupInfo.pay_methods?.find(
        (candidate) => minTopup >= getPaymentMinimum(topupInfo, candidate)
      )
      if (
        !method &&
        !topupInfo.enable_stripe_topup &&
        !topupInfo.enable_creem_topup &&
        !topupInfo.enable_waffo_topup &&
        !topupInfo.enable_waffo_pancake_topup
      ) {
        return
      }
      const defaultPaymentType =
        method?.type || getDefaultPaymentType(topupInfo, minTopup)
      calculatePaymentAmount(
        minTopup,
        defaultPaymentType,
        false,
        method ? paymentMethodGateway(method) : 'epay'
      )
    }
  }, [topupInfo, calculatePaymentAmount, props.subsite])

  // Get current payment type (selected or default)
  function getCurrentPaymentSelection(amount: number) {
    if (
      selectedPaymentMethod &&
      amount >= getPaymentMinimum(topupInfo, selectedPaymentMethod)
    ) {
      return selectedPaymentMethod
    }
    const method = topupInfo?.pay_methods?.find(
      (candidate) => amount >= getPaymentMinimum(topupInfo, candidate)
    )
    if (method) return method
    const type = getDefaultPaymentType(topupInfo, amount)
    return type ? { type, gateway: 'epay' } : undefined
  }

  // Handle preset selection
  const handleSelectPreset = (preset: PresetAmount) => {
    setTopupAmount(preset.value)
    setSelectedPreset(preset.value)
    const method = getCurrentPaymentSelection(preset.value)
    calculatePaymentAmount(
      preset.value,
      method?.type,
      false,
      method ? paymentMethodGateway(method) : 'epay'
    )
  }

  // Handle topup amount change
  const handleTopupAmountChange = (amount: number) => {
    setTopupAmount(amount)
    setSelectedPreset(null)
    const method = getCurrentPaymentSelection(amount)
    calculatePaymentAmount(
      amount,
      method?.type,
      false,
      method ? paymentMethodGateway(method) : 'epay'
    )
  }

  // Handle payment method selection
  const handlePaymentMethodSelect = async (
    method: PaymentMethod,
    waffoIndex: number | null = null
  ) => {
    if (topupAmount < getPaymentMinimum(topupInfo, method)) return
    setSelectedPaymentMethod(method)
    setSelectedWaffoMethodIndex(waffoIndex)
    setPaymentLoading(
      waffoIndex === null
        ? `${method.type}:${paymentMethodGateway(method)}:${method.name}`
        : `waffo-${waffoIndex}`
    )

    try {
      // Calculate payment amount and show confirmation dialog
      const quote = await calculatePaymentAmount(
        topupAmount,
        method.type,
        true,
        paymentMethodGateway(method)
      )
      if (quote > 0) setConfirmDialogOpen(true)
    } finally {
      setPaymentLoading(null)
    }
  }

  // Handle payment confirmation
  const handlePaymentConfirm = async () => {
    if (!selectedPaymentMethod) return

    const success = await dispatchSelectedPayment(
      selectedPaymentMethod,
      topupAmount,
      selectedWaffoMethodIndex,
      {
        regular: processPayment,
        waffo: processWaffoPayment,
        waffoPancake: processWaffoPancakePayment,
      }
    )

    if (success) {
      setConfirmDialogOpen(false)
      await refreshWallet()
    }
  }

  // Handle redemption
  const handleRedeem = async () => {
    if (!redemptionCode) return

    const success = await redeemCode(redemptionCode)
    if (success) {
      setRedemptionCode('')
      await refreshWallet()
    }
  }

  // Handle transfer
  const handleTransfer = async (amount: number) => {
    const success = await transferQuota(amount)
    if (success) {
      await refreshWallet()
    }
    return success
  }

  // Handle Creem product selection
  const handleCreemProductSelect = (product: CreemProduct) => {
    setSelectedCreemProduct(product)
    setCreemDialogOpen(true)
  }

  // Handle Creem payment confirmation
  const handleCreemConfirm = async () => {
    if (!selectedCreemProduct) return

    const success = await processCreemPayment(selectedCreemProduct.productId)
    if (success) {
      setCreemDialogOpen(false)
      setSelectedCreemProduct(null)
      await refreshWallet()
    }
  }

  const handleWaffoMethodSelect = (method: WaffoPayMethod, index: number) =>
    handlePaymentMethodSelect(
      { name: method.name, type: PAYMENT_TYPES.WAFFO, icon: method.icon },
      index
    )

  // Get discount rate for current topup amount
  const getDiscountRate = useCallback(() => {
    return topupInfo?.discount?.[topupAmount] || DEFAULT_DISCOUNT_RATE
  }, [topupInfo, topupAmount])
  const showPlatformReferral =
    props.platformReferral && props.initialPanel === 'referral'

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>
          {showPlatformReferral ? t('Referral rebate') : t('Wallet')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Content>
          {showPlatformReferral ? (
            <AffiliateRebatePage onClaimed={refreshWallet} />
          ) : (
            <div className='mx-auto flex w-full max-w-7xl flex-col gap-4 sm:gap-5'>
              <WalletStatsCard user={user} loading={userLoading} />

              <div id='wallet-add-funds' className='scroll-mt-4'>
                <RechargeFormCard
                  topupInfo={topupInfo}
                  subsite={props.subsite}
                  presetAmounts={presetAmounts}
                  selectedPreset={selectedPreset}
                  onSelectPreset={handleSelectPreset}
                  topupAmount={topupAmount}
                  onTopupAmountChange={handleTopupAmountChange}
                  paymentAmount={paymentAmount}
                  calculating={calculating}
                  onPaymentMethodSelect={handlePaymentMethodSelect}
                  paymentLoading={paymentLoading}
                  redemptionCode={redemptionCode}
                  onRedemptionCodeChange={setRedemptionCode}
                  onRedeem={handleRedeem}
                  redeeming={redeeming}
                  topupLink={topupInfo?.topup_link}
                  loading={topupLoading}
                  priceRatio={props.priceRatio}
                  usdExchangeRate={effectiveUsdExchangeRate}
                  creemProducts={topupInfo?.creem_products}
                  enableCreemTopup={topupInfo?.enable_creem_topup}
                  onCreemProductSelect={handleCreemProductSelect}
                  enableWaffoTopup={topupInfo?.enable_waffo_topup}
                  waffoPayMethods={topupInfo?.waffo_pay_methods}
                  onWaffoMethodSelect={handleWaffoMethodSelect}
                  enableWaffoPancakeTopup={
                    topupInfo?.enable_waffo_pancake_topup
                  }
                />
              </div>

              <div
                id='wallet-billing-history'
                ref={billingHistoryRef}
                className='min-w-0 scroll-mt-4'
              >
                <BillingHistoryCard
                  refreshKey={billingRefreshKey}
                  invoiceEnabled={props.invoiceEnabled}
                  paymentMethods={topupInfo?.pay_methods
                    ?.map((method) => method.type)
                    .filter(Boolean)}
                />
              </div>

              <SubscriptionPlansCard
                topupInfo={topupInfo}
                subsite={props.subsite}
                userQuota={user?.quota}
                onPurchaseSuccess={refreshWallet}
              />

              {props.platformReferral && (
                <AffiliateRewardsCard
                  user={user}
                  affiliateLink={affiliateLink}
                  onTransfer={() => setTransferDialogOpen(true)}
                  complianceConfirmed={
                    topupInfo?.payment_compliance_confirmed !== false
                  }
                  loading={affiliateLoading}
                />
              )}
            </div>
          )}
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <PaymentConfirmDialog
        open={confirmDialogOpen}
        onOpenChange={setConfirmDialogOpen}
        onConfirm={handlePaymentConfirm}
        topupAmount={topupAmount}
        paymentAmount={paymentAmount}
        paymentMethod={selectedPaymentMethod}
        calculating={calculating}
        processing={processing || waffoProcessing || pancakeProcessing}
        discountRate={getDiscountRate()}
        usdExchangeRate={effectiveUsdExchangeRate}
      />

      {props.platformReferral && (
        <TransferDialog
          open={transferDialogOpen}
          onOpenChange={setTransferDialogOpen}
          onConfirm={handleTransfer}
          availableQuota={user?.aff_quota ?? 0}
          transferring={transferring}
        />
      )}

      <CreemConfirmDialog
        open={creemDialogOpen}
        onOpenChange={setCreemDialogOpen}
        onConfirm={handleCreemConfirm}
        product={selectedCreemProduct}
        processing={creemProcessing}
      />
    </>
  )
}
