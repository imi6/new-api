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
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { GroupLabelsContext } from '@/components/group-labels-context'
import { PublicLayout } from '@/components/layout'
import { PageTransition } from '@/components/page-transition'
import { Markdown } from '@/components/ui/markdown'
import { apiKeyGroupPlatform } from '@/features/keys/lib/api-key-group-platforms'

import {
  LoadingSkeleton,
  EmptyState,
  SearchBar,
  PricingTable,
  PricingSidebar,
  PricingToolbar,
  ModelCardGrid,
  ModelDetailsDrawer,
} from './components'
import { GroupWatchDialog } from './components/group-watch-dialog'
import { VIEW_MODES } from './constants'
import { useFilters } from './hooks/use-filters'
import { usePricingData } from './hooks/use-pricing-data'
import { getOrderedPricingGroups } from './lib/model-helpers'

export function Pricing() {
  const { t } = useTranslation()
  const [selectedModelName, setSelectedModelName] = useState<string | null>(
    null
  )

  const {
    models,
    groupRatio,
    groupRatioChanges,
    groupPlatforms,
    groupLabels,
    usableGroup,
    endpointMap,
    autoGroups,
    modelOrder,
    modelPlazaDescription,
    isLoading,
    priceRate,
    usdExchangeRate,
  } = usePricingData()

  const availableGroups = useMemo(
    () => getOrderedPricingGroups(usableGroup, groupLabels.presentation),
    [usableGroup, groupLabels.presentation]
  )
  const watchableGroups = useMemo(
    () => availableGroups.filter((group) => Object.hasOwn(groupRatio, group)),
    [availableGroups, groupRatio]
  )
  // The platform of each group, resolved as the key dialog and the channel
  // status page do: the administrator's choice, else the group name.
  const groupPlatformOf = useMemo(() => {
    const map = new Map<string, string>()
    for (const group of availableGroups) {
      map.set(group, apiKeyGroupPlatform(group, groupPlatforms))
    }
    return map
  }, [availableGroups, groupPlatforms])

  const {
    searchInput,
    sortBy,
    platformFilter,
    groupFilter,
    quotaTypeFilter,
    endpointTypeFilter,
    tagFilter,
    tokenUnit,
    viewMode,
    showRechargePrice,
    setSearchInput,
    setSortBy,
    setPlatformFilter,
    setGroupFilter,
    setQuotaTypeFilter,
    setEndpointTypeFilter,
    setTagFilter,
    setTokenUnit,
    setViewMode,
    setShowRechargePrice,
    filteredModels,
    hasActiveFilters,
    activeFilterCount,
    availableTags,
    clearFilters,
    clearSearch,
  } = useFilters(models || [], groupPlatformOf, modelOrder)

  const handleModelClick = useCallback((modelName: string) => {
    setSelectedModelName(modelName)
  }, [])

  const selectedModel = useMemo(
    () =>
      selectedModelName
        ? (models || []).find(
            (model) => model.model_name === selectedModelName
          ) || null
        : null,
    [models, selectedModelName]
  )

  const handleClearAll = useCallback(() => {
    clearFilters()
    clearSearch()
  }, [clearFilters, clearSearch])

  const renderPricingContent = () => {
    if (filteredModels.length === 0) {
      return (
        <EmptyState
          searchQuery={searchInput}
          hasActiveFilters={hasActiveFilters}
          onClearFilters={handleClearAll}
        />
      )
    }

    if (viewMode === VIEW_MODES.CARD) {
      return (
        <ModelCardGrid
          models={filteredModels}
          onModelClick={handleModelClick}
          priceRate={priceRate}
          usdExchangeRate={usdExchangeRate}
          tokenUnit={tokenUnit}
          showRechargePrice={showRechargePrice}
          selectedGroup={groupFilter}
        />
      )
    }

    return (
      <PricingTable
        models={filteredModels}
        priceRate={priceRate}
        usdExchangeRate={usdExchangeRate}
        tokenUnit={tokenUnit}
        showRechargePrice={showRechargePrice}
        selectedGroup={groupFilter}
        onModelClick={handleModelClick}
      />
    )
  }

  if (isLoading) {
    return (
      <PublicLayout showMainContainer={false}>
        <div className='mx-auto w-full max-w-[1800px] px-3 pt-16 pb-8 sm:px-6 sm:pt-20 sm:pb-10 xl:px-8'>
          <LoadingSkeleton viewMode={viewMode} />
        </div>
      </PublicLayout>
    )
  }

  return (
    <GroupLabelsContext value={groupLabels}>
      <PublicLayout showMainContainer={false}>
        <div className='relative'>
          <div
            aria-hidden
            className='pointer-events-none absolute inset-x-0 top-0 h-[600px] opacity-20 dark:opacity-[0.10]'
            style={{
              background: [
                'radial-gradient(ellipse 60% 50% at 20% 20%, oklch(0.72 0.18 250 / 80%) 0%, transparent 70%)',
                'radial-gradient(ellipse 50% 40% at 80% 15%, oklch(0.65 0.15 200 / 60%) 0%, transparent 70%)',
                'radial-gradient(ellipse 40% 35% at 50% 70%, oklch(0.70 0.12 280 / 40%) 0%, transparent 70%)',
              ].join(', '),
              maskImage:
                'linear-gradient(to bottom, black 40%, transparent 100%)',
              WebkitMaskImage:
                'linear-gradient(to bottom, black 40%, transparent 100%)',
            }}
          />
          <PageTransition className='relative mx-auto w-full max-w-[1800px] px-3 pt-16 pb-8 sm:px-6 sm:pt-20 sm:pb-10 xl:px-8'>
            <header className='mx-auto mb-4 max-w-3xl pt-5 text-center sm:mb-6 sm:pt-10'>
              <h1 className='text-[clamp(2rem,5.5vw,3.5rem)] leading-[1.15] font-bold tracking-tight'>
                {t('Model Square')}
              </h1>
              <p className='text-muted-foreground/80 mt-3 text-sm sm:mt-4 sm:text-base'>
                {t('This site currently has {{count}} models enabled', {
                  count: models?.length || 0,
                })}
              </p>
              <p className='text-muted-foreground/60 mx-auto mt-2 max-w-2xl text-xs leading-relaxed sm:text-sm'>
                {t(
                  'Discover curated AI models, compare pricing and capabilities, and choose the right model for every scenario.'
                )}
              </p>
            </header>

            {modelPlazaDescription && (
              <section
                aria-label={t('Model Square pricing description')}
                className='bg-card mb-4 rounded-lg border px-4 py-4 sm:mb-6 sm:px-6'
              >
                <Markdown textOnly>{modelPlazaDescription}</Markdown>
              </section>
            )}

            {/* Small screens open the same filters from the toolbar instead. */}
            <PricingSidebar
              layout='bar'
              quotaTypeFilter={quotaTypeFilter}
              endpointTypeFilter={endpointTypeFilter}
              platformFilter={platformFilter}
              groupFilter={groupFilter}
              tagFilter={tagFilter}
              onQuotaTypeChange={setQuotaTypeFilter}
              onEndpointTypeChange={setEndpointTypeFilter}
              onPlatformChange={setPlatformFilter}
              onGroupChange={setGroupFilter}
              onTagChange={setTagFilter}
              groupPlatformOf={groupPlatformOf}
              groups={availableGroups}
              groupRatios={groupRatio}
              groupRatioChanges={groupRatioChanges}
              tags={availableTags}
              models={models || []}
              hasActiveFilters={hasActiveFilters}
              onClearFilters={clearFilters}
              className='hidden md:block'
            />

            <SearchBar
              value={searchInput}
              onChange={setSearchInput}
              onClear={clearSearch}
              placeholder={t(
                'Search model name, provider, endpoint, or tag...'
              )}
              className='mx-auto mt-4 max-w-2xl sm:mt-6 md:mt-5'
            />

            <main className='mt-4 min-w-0 space-y-4 sm:mt-6'>
              <PricingToolbar
                filteredCount={filteredModels.length}
                totalCount={models?.length}
                sortBy={sortBy}
                onSortChange={setSortBy}
                tokenUnit={tokenUnit}
                onTokenUnitChange={setTokenUnit}
                showRechargePrice={showRechargePrice}
                onRechargePriceChange={setShowRechargePrice}
                viewMode={viewMode}
                onViewModeChange={setViewMode}
                quotaTypeFilter={quotaTypeFilter}
                endpointTypeFilter={endpointTypeFilter}
                platformFilter={platformFilter}
                groupFilter={groupFilter}
                tagFilter={tagFilter}
                onQuotaTypeChange={setQuotaTypeFilter}
                onEndpointTypeChange={setEndpointTypeFilter}
                onPlatformChange={setPlatformFilter}
                onGroupChange={setGroupFilter}
                onTagChange={setTagFilter}
                groupPlatformOf={groupPlatformOf}
                groups={availableGroups}
                groupRatios={groupRatio}
                groupRatioChanges={groupRatioChanges}
                tags={availableTags}
                models={models || []}
                hasActiveFilters={hasActiveFilters}
                activeFilterCount={activeFilterCount}
                onClearFilters={clearFilters}
                groupWatchAction={
                  <GroupWatchDialog
                    groups={watchableGroups}
                    selectedGroup={groupFilter}
                  />
                }
              />

              {renderPricingContent()}
            </main>

            {selectedModel && (
              <ModelDetailsDrawer
                open={Boolean(selectedModel)}
                onOpenChange={(open) => {
                  if (!open) setSelectedModelName(null)
                }}
                model={selectedModel}
                groupRatio={groupRatio || {}}
                usableGroup={usableGroup || {}}
                endpointMap={
                  (endpointMap as Record<
                    string,
                    { path?: string; method?: string }
                  >) || {}
                }
                autoGroups={autoGroups || []}
                priceRate={priceRate ?? 1}
                usdExchangeRate={usdExchangeRate ?? 1}
                tokenUnit={tokenUnit}
                showRechargePrice={showRechargePrice}
              />
            )}
          </PageTransition>
        </div>
      </PublicLayout>
    </GroupLabelsContext>
  )
}
