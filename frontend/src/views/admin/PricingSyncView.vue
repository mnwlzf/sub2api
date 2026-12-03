<template>
  <AppLayout workspace>
    <div class="sync-workspace">
      <header class="sync-card sync-hero" data-testid="sync-workspace-header">
        <div class="sync-toolbar">
          <div class="flex min-w-0 flex-wrap items-center gap-2">
            <h1 class="text-base font-bold tracking-tight sm:text-lg">{{ t('admin.pricingSync.title') }}</h1>
            <span data-testid="config-status" class="sync-badge" :class="configReady && !configError && savedConfig.enabled ? 'sync-good' : 'sync-muted'">{{ t(configError ? 'admin.pricingSync.lifecycle.disconnected' : !configReady ? 'admin.pricingSync.lifecycle.loadingConfig' : `admin.pricingSync.${savedConfig.enabled ? 'enabled' : 'disabled'}`) }}</span>
          </div>
          <div class="sync-toolbar-actions">
            <button class="sync-action sync-action-preview" :disabled="busy || isRunning || dirty || stateStale" :aria-busy="pendingAction === 'preview'" @click="openRun(true)"><Icon :name="pendingAction === 'preview' ? 'refresh' : 'eye'" size="sm" aria-hidden="true" :class="{ 'animate-spin': pendingAction === 'preview' }" />{{ t(`admin.pricingSync.${pendingAction === 'preview' ? 'previewing' : 'preview'}`) }}</button>
            <button v-if="isRunning" class="sync-action sync-action-stop" :disabled="busy || isStopping || stateStale" :aria-busy="pendingAction === 'stop' || isStopping" @click="stopRun"><span v-if="pendingAction !== 'stop' && !isStopping" class="h-3 w-3 rounded-sm bg-current" aria-hidden="true"></span><Icon v-else name="refresh" size="sm" class="animate-spin" aria-hidden="true" />{{ t(`admin.pricingSync.${pendingAction === 'stop' || isStopping ? 'stopping' : 'stop'}`) }}</button>
            <button v-else class="sync-action sync-action-primary" :disabled="busy || !savedConfig.enabled || dirty || stateStale" :aria-busy="pendingAction === 'run'" @click="openRun(false)"><Icon :name="pendingAction === 'run' ? 'refresh' : 'play'" size="sm" aria-hidden="true" :class="{ 'animate-spin': pendingAction === 'run' }" />{{ t(`admin.pricingSync.${pendingAction === 'run' ? 'starting' : 'runNow'}`) }}</button>
            <button v-if="savedConfig.enabled" data-testid="pause-automation" class="sync-action sync-action-neutral" :disabled="busy || stateStale" :aria-busy="pendingAction === 'pause'" @click="pauseAutomation"><Icon v-if="pendingAction === 'pause'" name="refresh" size="sm" class="animate-spin" aria-hidden="true" />{{ t('admin.pricingSync.lifecycle.pause') }}</button>
            <button class="sync-action sync-action-neutral" :disabled="busy || refreshing" :aria-busy="refreshing" @click="refreshManually"><Icon name="refresh" size="sm" aria-hidden="true" :class="{ 'animate-spin': refreshing }" />{{ t(`admin.pricingSync.${refreshing ? 'refreshing' : 'refresh'}`) }}</button>
          </div>
        </div>
        <div class="sync-summary"><div class="sync-summary-values"><span data-testid="sync-live-state" class="font-semibold" :class="stateStale ? 'text-amber-700 dark:text-amber-300' : 'text-blue-700 dark:text-blue-300'">{{ t(`admin.pricingSync.lifecycle.${!configReady && !configError ? 'loadingConfig' : stateStale ? 'disconnected' : isStopping ? 'stopping' : isRunning ? 'running' : scheduleDue ? 'scheduleDue' : savedConfig.enabled ? 'scheduled' : 'paused'}`) }}<template v-if="runningRun"> #{{ runningRun.id }}</template></span><template v-if="configReady"><span>{{ t('admin.pricingSync.scope') }} · <strong>{{ savedConfig.group_ids.length ? t('admin.pricingSync.redesign.selectedCount', { count: savedConfig.group_ids.length }) : t('admin.pricingSync.allGroups') }}</strong></span><span>{{ t('admin.pricingSync.platformScope') }} · <strong>{{ savedConfig.platforms.length ? savedConfig.platforms.map(platformLabel).join(' / ') : t('admin.pricingSync.allPlatforms') }}</strong></span><span>{{ t(scheduleDue ? 'admin.pricingSync.lifecycle.scheduledFor' : 'admin.pricingSync.nextRun') }} · <span data-testid="schedule-time">{{ savedConfig.enabled ? formatTime(savedConfig.next_run_at) : t('admin.pricingSync.notScheduled') }}</span></span></template></div><button class="shrink-0 font-semibold text-blue-600 hover:underline dark:text-blue-300" @click="activeSection = 'settings'">{{ t('admin.pricingSync.settings') }} →</button></div>
        <div v-if="dirty" class="mt-2 flex flex-wrap items-center justify-between gap-2 rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-800 dark:bg-amber-950/30 dark:text-amber-200" role="status"><p>{{ t('admin.pricingSync.redesign.actionBlockedDirty') }}</p><div class="flex gap-3"><button class="font-semibold underline underline-offset-4" @click="activeSection = 'settings'">{{ t('admin.pricingSync.settings') }}</button><button class="font-semibold underline underline-offset-4" :disabled="busy" @click="hydrate(savedConfig)">{{ t('admin.pricingSync.discard') }}</button></div></div>
      </header>

      <div class="sync-body">
      <nav class="sync-navigation" role="tablist" :aria-label="t('admin.pricingSync.sectionNavigation')">
        <p class="hidden px-3 pb-2 pt-1 text-[10px] font-semibold uppercase tracking-widest text-gray-400 xl:block">{{ t('admin.pricingSync.redesign.workspace') }}</p>
        <button v-for="section in sections" :id="`sync-tab-${section}`" :key="section" type="button" role="tab" :aria-selected="activeSection === section" :aria-controls="`sync-${section}`" :tabindex="activeSection === section ? 0 : -1" :data-testid="`section-${section}`" class="sync-nav-item" :class="activeSection === section ? 'sync-nav-active' : ''" @click="activeSection = section" @keydown="navigateSection($event, section)"><span class="flex items-center gap-2"><Icon :name="sectionIcons[section]" size="sm" aria-hidden="true" /><span>{{ t(`admin.pricingSync.workspace.${section}`) }}</span></span><span v-if="section === 'settings' && dirty" class="inline-block h-1.5 w-1.5 rounded-full bg-amber-400" /><span v-else-if="section === 'execution' && isRunning" class="h-1.5 w-1.5 animate-pulse rounded-full bg-blue-500" /></button>
      </nav>
      <div ref="contentPane" class="sync-content space-y-4" tabindex="0" role="region" :aria-label="t(`admin.pricingSync.workspace.${activeSection}`)" data-testid="sync-content">
      <p v-if="refreshError" data-testid="refresh-error" role="alert" class="rounded-lg bg-amber-50 p-3 text-xs text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">{{ t('admin.pricingSync.lifecycle.refreshFailed') }} {{ refreshError }} · {{ t('admin.pricingSync.lifecycle.lastUpdated') }} {{ lastUpdated ? formatTime(new Date(lastUpdated).toISOString()) : '—' }}</p>
      <p v-else-if="stateReady && stateStale" role="status" class="rounded-lg bg-amber-50 p-3 text-xs text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">{{ t('admin.pricingSync.lifecycle.refreshPending') }} · {{ t('admin.pricingSync.lifecycle.lastUpdated') }} {{ lastUpdated ? formatTime(new Date(lastUpdated).toISOString()) : '—' }}</p>
      <p v-if="detailError" data-testid="detail-error" role="alert" class="rounded-lg bg-amber-50 p-3 text-xs text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">{{ t('admin.pricingSync.lifecycle.detailRefreshFailed') }} {{ detailError }}</p>
      <p v-if="scheduleDelayed" data-testid="schedule-delayed" role="status" class="rounded-lg bg-amber-50 p-3 text-xs text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">{{ t('admin.pricingSync.lifecycle.scheduleDelayed') }}</p>
      <p v-if="error" role="alert" class="rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950/30 dark:text-red-300">{{ error }}</p>
      <div v-if="configConflict" role="alert" class="rounded-lg bg-amber-50 p-3 text-xs text-amber-800 dark:bg-amber-950/30 dark:text-amber-200"><p>{{ t('admin.pricingSync.lifecycle.configConflict') }}</p><button class="mt-2 font-semibold underline" :disabled="busy" @click="hydrate(savedConfig)">{{ t('admin.pricingSync.lifecycle.reloadSettings') }}</button></div>
      <div v-if="actionMessage && !isStopping" role="status" class="flex items-start justify-between gap-3 rounded-lg bg-emerald-50 px-3 py-2 text-xs leading-5 text-emerald-800 dark:bg-emerald-950/30 dark:text-emerald-200"><p>{{ actionMessage }}</p><button class="shrink-0 rounded p-0.5 focus-visible:ring-2 focus-visible:ring-blue-500" :aria-label="t('admin.pricingSync.audit.close')" @click="actionMessage = ''"><Icon name="x" size="sm" aria-hidden="true" /></button></div>
      <div v-if="isStopping" role="status" data-testid="stop-progress" class="rounded-lg bg-amber-50 p-3 text-xs leading-5 text-amber-800 dark:bg-amber-950/30 dark:text-amber-200"><strong>{{ t('admin.pricingSync.lifecycle.stopping') }} #{{ runningRun?.id }}</strong><p>{{ t('admin.pricingSync.lifecycle.stopWaiting') }}</p><p>{{ t(savedConfig.enabled ? 'admin.pricingSync.lifecycle.stopScheduleEnabled' : 'admin.pricingSync.lifecycle.paused') }}</p><p>{{ runningRun?.current }}</p></div>
      <p v-if="savedConfig.schedule_note && ['execution', 'settings'].includes(activeSection)" class="rounded-lg bg-blue-50 px-3 py-2 text-xs leading-5 text-blue-800 dark:bg-blue-950/30 dark:text-blue-200">{{ t(`admin.pricingSync.lifecycle.${savedConfig.schedule_note}`) }} {{ formatTime(savedConfig.schedule_deferred_at) }} · {{ t('admin.pricingSync.nextRun') }} {{ formatTime(savedConfig.next_run_at) }}</p>
      <div v-if="!followLatest" data-testid="history-pinned" class="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-gray-100 px-3 py-2 text-xs dark:bg-gray-800"><span>{{ t('admin.pricingSync.lifecycle.historyPinned') }} #{{ selectedRun?.id }}</span><button class="font-semibold text-blue-600 underline dark:text-blue-300" @click="returnToLatest">{{ t('admin.pricingSync.lifecycle.followLatest') }}</button></div>
      <p v-if="selectedRun?.stop_reason && selectedRun.status !== 'running'" class="rounded-lg bg-gray-100 px-3 py-2 text-xs leading-5 dark:bg-gray-800">{{ t(`admin.pricingSync.lifecycle.${selectedRun.stop_reason}`) }}</p>
      <p v-if="!configReady && !configError" data-testid="config-loading" role="status" class="rounded-lg bg-blue-50 p-3 text-xs text-blue-800 dark:bg-blue-950/30 dark:text-blue-200">{{ t('admin.pricingSync.lifecycle.loadingConfigHint') }}</p>
      <p v-if="configReady && !configError && !savedConfig.enabled" data-testid="automation-disabled" class="rounded-lg bg-blue-50 px-3 py-2 text-xs leading-5 text-blue-800 dark:bg-blue-950/30 dark:text-blue-200" role="status">{{ t('admin.pricingSync.redesign.actionBlockedDisabled') }}</p>
      <div v-if="selectedRun && !['execution', 'settings', 'history', 'aliases', 'reviews'].includes(activeSection)" class="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-gray-100 px-4 py-3 text-xs text-gray-600 dark:bg-gray-800 dark:text-gray-300"><span>{{ t('admin.pricingSync.audit.context') }} #{{ selectedRun.id }} · {{ formatTime(selectedRun.started_at) }} · {{ statusText(selectedRun.status) }}{{ selectedRun.preview ? ` · ${t('admin.pricingSync.previewLabel')}` : '' }}</span><button class="font-semibold text-blue-600 hover:underline dark:text-blue-300" @click="activeSection = 'execution'">{{ t('admin.pricingSync.workspace.execution') }} →</button></div>
      <section v-if="selectedRun && activeSection === 'execution'" class="rounded-xl border border-gray-200 bg-white p-4 dark:border-gray-700 dark:bg-gray-900"><div class="mb-3 flex flex-wrap items-center justify-between gap-2"><h3 class="text-xs font-semibold">{{ t('admin.pricingSync.runScope.recorded') }}</h3><span v-if="selectedRun.scope" class="text-[11px] text-gray-500">{{ t(selectedRun.scope_overridden ? 'admin.pricingSync.runScope.custom' : 'admin.pricingSync.runScope.saved') }}</span></div><PricingSyncScopeSummary :scope="selectedRun.scope" :groups="directoryGroups" /></section>
      <section id="sync-settings" v-show="activeSection === 'settings'" role="tabpanel" aria-labelledby="sync-tab-settings" class="sync-card sync-settings scroll-mt-36">
        <div class="flex items-start justify-between gap-3">
          <div><h2 class="text-lg font-bold">{{ t('admin.pricingSync.settings') }}</h2><p class="mt-1 text-sm text-gray-500">{{ t('admin.pricingSync.settingsHint') }}</p></div>
          <button class="sync-action sync-action-primary shrink-0" :disabled="busy || !dirty || configConflict || configStale" :aria-busy="pendingAction === 'save'" @click="saveSettings"><Icon :name="pendingAction === 'save' ? 'refresh' : 'check'" size="sm" aria-hidden="true" :class="{ 'animate-spin': pendingAction === 'save' }" />{{ t(`admin.pricingSync.${pendingAction === 'save' ? 'saving' : isRunning && dirty ? 'lifecycle.saveAndStop' : 'save'}`) }}<span v-if="dirty && !busy" class="h-1.5 w-1.5 rounded-full bg-white" aria-hidden="true"></span></button>
        </div>
        <fieldset v-if="configReady" class="min-w-0" :disabled="Boolean(configError)">
        <div class="mt-5 flex flex-wrap gap-2 border-b border-gray-100 pb-3 dark:border-gray-800" role="tablist" :aria-label="t('admin.pricingSync.settings')"><button v-for="part in settingSections" :id="`setting-tab-${part}`" :key="part" role="tab" :aria-selected="settingSection === part" :aria-controls="`setting-panel-${part}`" :tabindex="settingSection === part ? 0 : -1" class="rounded-lg px-3 py-2 text-sm font-medium" :class="settingSection === part ? 'bg-blue-50 text-blue-700 dark:bg-blue-950/40 dark:text-blue-300' : 'text-gray-500 hover:bg-gray-50 dark:hover:bg-gray-800'" @click="settingSection = part" @keydown="navigateSettings($event, part)">{{ t(`admin.pricingSync.workspace.${part}`) }}</button></div>
        <div id="setting-panel-general" v-show="settingSection === 'general'" role="tabpanel" aria-labelledby="setting-tab-general">
        <div class="mt-5 grid gap-5 md:grid-cols-2">
          <label class="flex items-center justify-between gap-4 rounded-xl border border-gray-200 p-4 dark:border-gray-700"><span><span class="block font-medium">{{ t('admin.pricingSync.enableLabel') }}</span><span class="mt-1 block text-xs text-gray-500">{{ t('admin.pricingSync.enableHint') }}</span></span><input v-model="form.enabled" data-testid="sync-enabled" type="checkbox" class="h-5 w-5 accent-blue-600" /></label>
          <label class="space-y-2"><span class="block text-sm font-medium">{{ t('admin.pricingSync.interval') }}</span><div class="flex gap-2"><input v-model.number="intervalValue" aria-label="Interval" type="number" min="1" class="input w-28" /><select v-model="intervalUnit" aria-label="Interval unit" class="input flex-1"><option value="minutes">{{ t('admin.pricingSync.minutes') }}</option><option value="hours">{{ t('admin.pricingSync.hours') }}</option><option value="days">{{ t('admin.pricingSync.days') }}</option></select></div></label>
          <label class="space-y-2"><span class="block text-sm font-medium">{{ t('admin.pricingSync.scope') }}</span><select v-model="scope" data-testid="sync-group-scope" class="input w-full"><option value="all">{{ t('admin.pricingSync.allGroups') }}</option><option value="selected">{{ t('admin.pricingSync.selectedGroups') }}</option></select></label>
          <label class="space-y-2"><span class="block text-sm font-medium">{{ t('admin.pricingSync.platformScope') }}</span><select v-model="platformScope" data-testid="sync-platform-scope" class="input w-full"><option value="all">{{ t('admin.pricingSync.allPlatforms') }}</option><option v-if="form.platforms.length > 1" value="custom">{{ form.platforms.map(platformLabel).join(' / ') }}</option><option v-for="platform in availablePlatforms" :key="platform" :value="platform">{{ platformLabel(platform) }}</option></select></label>
          <div class="space-y-3"><label class="flex items-center gap-2 text-sm"><input v-model="form.auto_create" type="checkbox" class="h-4 w-4 accent-blue-600" />{{ t('admin.pricingSync.autoCreate') }}</label><label class="flex items-center gap-2 text-sm"><input v-model="form.update_existing" type="checkbox" class="h-4 w-4 accent-blue-600" />{{ t('admin.pricingSync.updateManaged') }}</label></div>
        </div>
        <div v-if="scope === 'selected'" class="mt-4 rounded-xl border border-gray-200 p-4 dark:border-gray-700"><div class="mb-3 flex flex-wrap items-center justify-between gap-3"><input v-model="groupSearch" class="input w-full sm:w-64" :aria-label="t('admin.pricingSync.redesign.groupSearch')" :placeholder="t('admin.pricingSync.redesign.groupSearch')" /><span class="text-xs font-medium text-gray-500">{{ t('admin.pricingSync.redesign.selectedCount', { count: form.group_ids.length }) }}</span></div><div class="flex max-h-48 flex-wrap gap-2 overflow-y-auto"><button v-for="group in searchedGroups" :key="group.id" class="rounded-lg border px-3 py-2 text-sm" :aria-pressed="form.group_ids.includes(group.id)" :class="form.group_ids.includes(group.id) ? 'border-blue-500 bg-blue-50 text-blue-700 dark:bg-blue-950/30 dark:text-blue-200' : 'border-gray-200 hover:border-gray-400 dark:border-gray-700'" @click="toggleGroup(group.id)">{{ group.name }}</button><p v-if="!searchedGroups.length" class="p-3 text-xs text-gray-500">{{ t('admin.pricingSync.noDetails') }}</p></div></div>
        <p class="mt-3 text-xs leading-5 text-gray-500">{{ t('admin.pricingSync.scopeSafety') }}</p>
        </div>
        <div id="setting-panel-calculation" v-show="settingSection === 'calculation'" role="tabpanel" aria-labelledby="setting-tab-calculation" class="mt-5 space-y-4">
          <PricingSyncPolicyPanel />
        </div>
        <div id="setting-panel-protection" v-show="settingSection === 'protection'" role="tabpanel" aria-labelledby="setting-tab-protection" class="space-y-4">
          <p class="rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm leading-6 text-amber-900 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-200">{{ t('admin.pricingSync.rebuild.upgrade') }}</p>
            <label class="flex cursor-pointer items-start gap-3 rounded-xl border border-gray-200 p-4 dark:border-gray-700"><input v-model="form.probe_enabled" data-testid="probe-enabled" type="checkbox" class="mt-1 h-4 w-4 accent-blue-600" /><span><span class="block text-sm font-semibold">{{ t('admin.pricingSync.probeTitle') }}</span><span class="mt-1 block text-xs leading-6 text-gray-500">{{ t('admin.pricingSync.probeHint') }}</span></span></label>
        <div class="mt-5 grid gap-4 lg:grid-cols-2">
          <div class="rounded-xl border border-gray-200 p-4 dark:border-gray-700"><div class="flex items-center justify-between gap-3"><strong>{{ t('admin.pricingSync.limitTitle') }}</strong><span class="sync-badge sync-good">{{ t('admin.pricingSync.limitAuto') }}</span></div><p class="mt-2 text-sm leading-6 text-gray-500">{{ t('admin.pricingSync.limitHint') }}</p></div>
          <label class="space-y-2 rounded-xl border border-gray-200 p-4 dark:border-gray-700"><span class="block font-medium">{{ t('admin.pricingSync.lockedModels') }}</span><textarea v-model="lockedText" class="input min-h-20 w-full" :placeholder="t('admin.pricingSync.lockedPlaceholder')" /><span class="block text-xs leading-5 text-gray-500">{{ t('admin.pricingSync.lockedHint') }}</span></label>
        </div>
        </div>
        <div id="setting-panel-ai" v-show="settingSection === 'ai'" role="tabpanel" aria-labelledby="setting-tab-ai" class="mt-5 space-y-4">
          <div class="grid gap-4">

            <div class="rounded-xl bg-gray-50 p-4 dark:bg-gray-800/50"><h3 class="text-sm font-semibold">{{ t('admin.pricingSync.matchPolicy') }}</h3><ol class="mt-2 flex flex-wrap items-center gap-2 text-xs text-gray-500"><li class="rounded-lg bg-white px-3 py-2 dark:bg-gray-900">1 · {{ t('admin.pricingSync.aliases.exactStep') }}</li><li aria-hidden="true">→</li><li class="rounded-lg bg-white px-3 py-2 dark:bg-gray-900">2 · {{ t('admin.pricingSync.aliases.aliasStep') }}</li><li aria-hidden="true">→</li><li class="rounded-lg bg-white px-3 py-2 dark:bg-gray-900">3 · {{ form.ai_enabled ? t('admin.pricingSync.aliases.aiStep') : t('admin.pricingSync.ai.disabled') }}</li></ol></div>
          </div>
          <PricingSyncAISettings v-model="form" />
        </div>
        <details class="mt-5 border-t border-gray-100 pt-4 text-xs dark:border-gray-800"><summary class="cursor-pointer font-medium text-gray-500">{{ t('admin.pricingSync.redesign.billingPriority') }}</summary><p class="mt-2 leading-6 text-gray-500">{{ t('admin.pricingSync.safetyHint') }}</p><p class="mt-2 leading-6 text-gray-500">{{ t('admin.pricingSync.sourceNote') }}</p></details>
        </fieldset>
      </section>

      <section id="sync-execution" v-show="activeSection === 'execution'" role="tabpanel" aria-labelledby="sync-tab-execution" class="sync-card scroll-mt-36">
        <details class="mb-4 border-b border-gray-100 pb-3 text-xs text-gray-500 dark:border-gray-800"><summary class="cursor-pointer font-medium">{{ t('admin.pricingSync.redesign.tipTitle') }}</summary><p class="mt-2 leading-6">{{ t('admin.pricingSync.intro') }}</p><p class="mt-1 leading-6">{{ t('admin.pricingSync.redesign.tip') }}</p></details>
        <button v-if="isRunning && selectedRun?.id !== runningRun?.id" class="mb-4 w-full rounded-xl bg-blue-50 p-3 text-left text-sm text-blue-800 dark:bg-blue-950/30 dark:text-blue-200" @click="selectRun(runningRun!.id, true)">{{ t('admin.pricingSync.showLive') }}</button>
        <div class="flex flex-wrap items-center justify-between gap-3"><div><h2 class="text-lg font-bold">{{ t('admin.pricingSync.execution') }}</h2><p class="mt-1 text-sm text-gray-500">{{ t('admin.pricingSync.workflowHint') }}</p></div><span v-if="selectedRun" class="sync-badge" :class="badgeClass(selectedRun.status)">{{ selectedRun.preview ? t('admin.pricingSync.previewLabel') + ' · ' : '' }}{{ statusText(selectedRun.status) }}</span></div>
        <div v-if="!selectedRun" class="py-12 text-center text-gray-500"><p>{{ t('admin.pricingSync.empty') }}</p><p class="mt-2 text-sm">{{ t('admin.pricingSync.emptyHint') }}</p></div>
        <template v-else>
          <div class="mt-5 rounded-xl bg-gray-50 p-4 dark:bg-gray-800/60"><div class="flex flex-wrap items-center justify-between gap-3 text-sm"><strong class="flex items-center gap-2"><span v-if="selectedRun.status === 'running'" class="h-2 w-2 animate-pulse rounded-full bg-blue-500"></span>{{ selectedRun.status === 'running' ? selectedRun.current : statusText(selectedRun.status) }}</strong><span class="text-xs text-gray-500">{{ t('admin.pricingSync.progress', { done: selectedRun.groups_done, total: selectedRun.groups_total }) }} · {{ t('admin.pricingSync.accountProgress', { done: selectedRun.accounts_done, total: selectedRun.accounts_total }) }} · {{ elapsed(selectedRun) }}</span></div><div class="mt-4 h-1.5 overflow-hidden rounded-full bg-gray-200 dark:bg-gray-700" role="progressbar" :aria-valuenow="completedSteps" :aria-valuemax="selectedRun.steps.length" :aria-label="t('admin.pricingSync.execution')" aria-valuemin="0"><div class="h-full rounded-full bg-blue-500 transition-all duration-500" :style="{ width: `${progressPercent}%` }"></div></div><p class="mt-2 text-xs text-gray-500">{{ t('admin.pricingSync.completedSteps', { done: completedSteps, total: selectedRun.steps.length }) }}</p></div>
          <div v-if="selectedRun.exchange_rate" class="mt-4 rounded-xl border border-blue-200 bg-blue-50/50 p-4 dark:border-blue-900 dark:bg-blue-950/20" data-testid="run-exchange-rate"><div class="flex flex-wrap items-center justify-between gap-3"><strong class="text-sm">{{ t('admin.pricingSync.calculation.factor') }} × {{ Math.max(selectedRun.exchange_rate.rate, 6.6667) }}</strong><span class="text-xs text-gray-500">{{ selectedRun.exchange_rate.source }} · {{ selectedRun.exchange_rate.rate_date || '—' }}</span></div><p class="mt-2 text-xs leading-5 text-gray-500">{{ selectedRun.exchange_rate.message }} · {{ t('admin.pricingSync.calculation.fetched') }} {{ formatTime(selectedRun.exchange_rate.fetched_at) }}</p></div>
          <div class="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-3"><div v-for="(step, index) in selectedRun.steps" :key="step.key" class="rounded-xl border p-4" :class="step.status === 'running' ? 'border-blue-400 bg-blue-50 dark:bg-blue-950/20' : 'border-gray-200 dark:border-gray-700'"><div class="flex items-center gap-2"><span class="h-2.5 w-2.5 shrink-0 rounded-full" :class="dotClass(step.status)"></span><span class="text-sm font-semibold">{{ index + 1 }}. {{ t(`admin.pricingSync.steps.${step.key}`) }}</span><span class="ml-auto text-xs text-gray-500">{{ statusText(step.status) }}</span></div><p class="mt-2 text-xs leading-5 text-gray-500">{{ step.message || t('admin.pricingSync.waiting') }}</p></div></div>
          <p v-if="selectedRun.preview" class="mt-4 rounded-lg bg-blue-50 p-3 text-sm text-blue-800 dark:bg-blue-950/30 dark:text-blue-200">{{ t('admin.pricingSync.previewHint') }}</p>
          <div class="mt-5 grid grid-cols-2 gap-3 lg:grid-cols-5"><div class="sync-stat"><span>{{ t('admin.pricingSync.summaryCreated', { count: selectedRun.created }) }}</span><strong>{{ selectedRun.created }}</strong></div><div class="sync-stat"><span>{{ t('admin.pricingSync.summaryAdded', { count: selectedRun.added }) }}</span><strong>{{ selectedRun.added }}</strong></div><div class="sync-stat"><span>{{ t('admin.pricingSync.summaryUpdated', { count: selectedRun.updated }) }}</span><strong>{{ selectedRun.updated }}</strong></div><div class="sync-stat"><span>{{ t(selectedRun.preview ? 'admin.pricingSync.rebuild.removalPlan' : 'admin.pricingSync.summaryRemoved', { count: selectedRun.removed || 0 }) }}</span><strong class="text-rose-600">{{ selectedRun.removed || 0 }}</strong></div><div class="sync-stat"><span>{{ t('admin.pricingSync.summaryWarnings', { count: selectedRun.warnings }) }}</span><strong>{{ selectedRun.warnings }}</strong></div></div>
          <PricingSyncRebuildSummary :items="selectedRun.rebuilds" />
        </template>
        <div class="mt-5 grid gap-3 sm:grid-cols-3"><button v-for="section in ['accounts', 'matching', 'changes'] as const" :key="section" class="rounded-xl border border-gray-200 p-4 text-left transition hover:border-blue-300 hover:bg-blue-50 dark:border-gray-700 dark:hover:bg-blue-950/30" @click="activeSection = section"><span class="block text-sm font-semibold">{{ t(`admin.pricingSync.workspace.${section}`) }} →</span><span class="mt-1 block text-xs leading-5 text-gray-500">{{ t(`admin.pricingSync.workspace.${section}Hint`) }}</span></button></div>
      </section>
      <section id="sync-accounts" v-show="activeSection === 'accounts'" role="tabpanel" aria-labelledby="sync-tab-accounts" class="sync-card">
        <header class="mb-5 flex flex-wrap items-start justify-between gap-3"><div><h2 class="text-lg font-bold">{{ t('admin.pricingSync.workspace.accounts') }}</h2><p class="mt-1 text-sm leading-6 text-gray-500">{{ t('admin.pricingSync.inspection.accountsIntro') }}</p></div><span class="ps-pill ps-neutral">{{ t('admin.pricingSync.inspection.readOnly') }}</span></header>
        <div class="mb-4 grid grid-cols-2 gap-3 xl:grid-cols-4" aria-live="polite"><div class="ps-stat"><span class="ps-label">{{ t('admin.pricingSync.inspection.accountRecords') }}</span><strong>{{ diagnosticAccounts.length }}</strong></div><div class="ps-stat"><span class="ps-label">{{ t('admin.pricingSync.inspection.adopted') }}</span><strong class="text-emerald-600">{{ diagnosticCounts.ready }}</strong></div><button class="ps-stat hover:border-amber-300" :aria-pressed="modelFilter === 'issue'" @click="modelFilter = modelFilter === 'issue' ? 'all' : 'issue'"><span class="ps-label">{{ t('admin.pricingSync.inspection.needsAttention') }}</span><strong class="text-amber-600">{{ diagnosticCounts.issue }}</strong></button><button class="ps-stat hover:border-gray-400" :aria-pressed="diagnosticSkipFilter === 'skipped'" @click="diagnosticSkipFilter = diagnosticSkipFilter === 'skipped' ? 'all' : 'skipped'"><span class="ps-label">{{ t('admin.pricingSync.filterSkipped') }}</span><strong>{{ diagnosticCounts.skippedAccounts }}</strong></button></div>
        <section class="mb-4 rounded-xl border border-gray-200 bg-gray-50/60 p-4 dark:border-gray-700 dark:bg-gray-800/30" :aria-label="t('admin.pricingSync.inspection.filters')">
          <div class="grid items-end gap-3 sm:grid-cols-2 xl:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)_minmax(0,1fr)_minmax(0,0.8fr)_auto]">
            <label class="space-y-1.5 text-xs font-medium text-gray-500"><span>{{ t('admin.pricingSync.inspection.searchLabel') }}</span><input v-model="search" data-testid="diagnostic-search" class="input min-w-52 flex-1" :aria-label="t('admin.pricingSync.search')" :placeholder="t('admin.pricingSync.search')" /></label>
            <label class="space-y-1.5 text-xs font-medium text-gray-500"><span>{{ t('admin.pricingSync.filterGroup') }}</span><select v-model="diagnosticGroup" data-testid="diagnostic-group" class="input w-full"><option value="all">{{ t('admin.pricingSync.filterAllGroups') }}</option><option v-for="group in diagnosticGroupOptions" :key="group.id" :value="group.id">{{ group.name }}</option></select></label>
            <label class="space-y-1.5 text-xs font-medium text-gray-500"><span>{{ t('admin.pricingSync.filterAccount') }}</span><select v-model="diagnosticAccount" data-testid="diagnostic-account" class="input w-full"><option value="all">{{ t('admin.pricingSync.filterAllAccounts') }}</option><option v-for="account in diagnosticAccountOptions" :key="account.id" :value="account.id">{{ account.name }}</option></select></label>
            <label class="space-y-1.5 text-xs font-medium text-gray-500"><span>{{ t('admin.pricingSync.filterSkippedAccount') }}</span><select v-model="diagnosticSkipFilter" data-testid="diagnostic-skip-filter" class="input w-full"><option value="all">{{ t('admin.pricingSync.filterAllSkipStates') }}</option><option value="skipped">{{ t('admin.pricingSync.filterOnlySkipped') }}</option><option value="not_skipped">{{ t('admin.pricingSync.filterNotSkipped') }}</option></select></label>
            <button class="sync-action sync-action-neutral" :disabled="!diagnosticFiltersActive" @click="resetDiagnosticFilters">{{ t('admin.pricingSync.clearFilters') }}</button>
          </div>
          <details class="mt-3 border-t border-gray-200 pt-3 dark:border-gray-700"><summary class="flex cursor-pointer list-none items-center justify-between gap-2 text-xs font-medium text-gray-500"><span>{{ t('admin.pricingSync.inspection.moreFilters') }} <span v-if="diagnosticExtraFilters" class="ml-1 rounded bg-blue-100 px-1.5 py-0.5 text-blue-700 dark:bg-blue-950 dark:text-blue-200">{{ diagnosticExtraFilters }}</span></span><Icon name="chevronDown" size="sm" aria-hidden="true" /></summary><div class="mt-3 grid gap-3 sm:grid-cols-3"><label class="space-y-1.5 text-xs font-medium text-gray-500"><span>{{ t('admin.pricingSync.filterAccountState') }}</span><select v-model="diagnosticState" data-testid="diagnostic-state" class="input w-full"><option value="all">{{ t('admin.pricingSync.filterAllStates') }}</option><option value="participated">{{ t('admin.pricingSync.filterParticipated') }}</option><option value="skipped">{{ t('admin.pricingSync.filterSkipped') }}</option><option value="attention">{{ t('admin.pricingSync.filterAttention') }}</option><option value="not_in_run">{{ t('admin.pricingSync.filterNoFlow') }}</option></select></label><label class="space-y-1.5 text-xs font-medium text-gray-500"><span>{{ t('admin.pricingSync.modelFilter') }}</span><select v-model="modelFilter" class="input w-full" :aria-label="t('admin.pricingSync.modelFilter')"><option value="all">{{ t('admin.pricingSync.modelFilterAll') }}</option><option value="ready">{{ t('admin.pricingSync.modelFilterReady') }}</option><option value="issue">{{ t('admin.pricingSync.modelFilterIssue') }}</option><option value="no_price">{{ t('admin.pricingSync.modelFilterNoPrice') }}</option><option value="account_filtered">{{ t('admin.pricingSync.modelFilterAccount') }}</option></select></label><label class="space-y-1.5 text-xs font-medium text-gray-500"><span>{{ t('admin.pricingSync.audit.filter') }}</span><select v-model="matchFilter" data-testid="match-filter" class="input w-full" :aria-label="t('admin.pricingSync.audit.filter')"><option value="all">{{ t('admin.pricingSync.audit.allMethods') }}</option><option value="exact">{{ t('admin.pricingSync.audit.exact') }}</option><option value="alias">{{ t('admin.pricingSync.audit.alias') }}</option><option value="ai">{{ t('admin.pricingSync.audit.ai') }}</option><option value="unresolved">{{ t('admin.pricingSync.audit.unresolved') }}</option></select></label></div></details>
          <div class="mt-3 flex flex-wrap items-center gap-3 text-xs text-gray-500"><span>{{ t('admin.pricingSync.filteredAccounts', { shown: diagnosticAccounts.length, total: groupAccounts.length }) }}</span><span>{{ directoryLoading ? t('admin.pricingSync.directoryLoading') : t('admin.pricingSync.directoryCount', { loaded: directoryAccounts.length, total: directoryTotal }) }}</span><button v-if="directoryAccounts.length < directoryTotal" class="font-medium text-blue-600 hover:underline dark:text-blue-300" :disabled="directoryLoading" data-testid="directory-more" @click="loadDirectoryAccounts(true)">{{ t('admin.pricingSync.directoryMore') }}</button></div><p v-if="groupLoadError" class="mt-2 text-sm text-amber-700 dark:text-amber-300" role="alert">{{ t('admin.pricingSync.groupDirectoryError') }} <button class="underline" @click="loadDirectoryGroups">{{ t('admin.pricingSync.directoryRetry') }}</button></p><p v-if="directoryError" class="mt-2 text-sm text-amber-700 dark:text-amber-300" role="alert">{{ directoryError }} <button class="underline" @click="loadDirectoryAccounts()">{{ t('admin.pricingSync.directoryRetry') }}</button></p>

        </section>
        <PricingSyncAccountInspector :rows="diagnosticRows" :run-id="selectedRun?.id" @audit="openAudit"><template #pagination><div class="flex flex-wrap items-center justify-between gap-2 p-3"><label class="flex items-center gap-2 text-xs text-gray-500">{{ t('admin.pricingSync.accountsPerPage') }}<select v-model.number="diagnosticPageSize" data-testid="diagnostic-page-size" class="input !w-16 !px-2 !py-1 text-xs"><option :value="10">10</option><option :value="20">20</option><option :value="50">50</option></select></label><div class="flex items-center gap-2"><button class="ps-button !p-1.5" data-testid="diagnostic-previous" :aria-label="t('pagination.previous')" :disabled="diagnosticPage === 1" @click="diagnosticPage--"><Icon name="chevronLeft" size="sm" /></button><span class="ps-muted tabular-nums">{{ diagnosticPage }} / {{ diagnosticTotalPages }}</span><button class="ps-button !p-1.5" data-testid="diagnostic-next" :aria-label="t('pagination.next')" :disabled="diagnosticPage >= diagnosticTotalPages" @click="diagnosticPage++"><Icon name="chevronRight" size="sm" /></button></div></div></template></PricingSyncAccountInspector>
      </section>
      <section id="sync-matching" v-show="activeSection === 'matching'" role="tabpanel" aria-labelledby="sync-tab-matching" class="sync-card"><PricingSyncMatchWorkspace :run="selectedRun" @review="activeSection = 'reviews'" @audit="(audit, model, context, outcome) => openAudit(audit, model, context, outcome)" /></section>
      <section v-if="activeSection === 'aliases' || activeSection === 'reviews'" :id="`sync-${activeSection}`" role="tabpanel" :aria-labelledby="`sync-tab-${activeSection}`" class="sync-card"><PricingSyncAliasWorkspace :mode="activeSection" :run="selectedRun" :platform-options="availablePlatforms" @audit="openAudit" /></section>
      <section id="sync-changes" v-show="activeSection === 'changes'" role="tabpanel" aria-labelledby="sync-tab-changes" class="sync-card"><h2 class="text-lg font-bold">{{ t('admin.pricingSync.workspace.changes') }}</h2><p class="mt-1 text-sm text-gray-500">{{ t('admin.pricingSync.workspace.changesHint') }}</p><p v-if="!selectedRun" class="py-12 text-center text-gray-500">{{ t('admin.pricingSync.empty') }}</p>
        <template v-if="selectedRun">
          <PricingSyncRebuildSummary :items="selectedRun.rebuilds" />
          <details v-if="selectedRun.channel_commits?.length" class="mt-4 rounded-xl border border-gray-200 p-4 text-xs dark:border-gray-700"><summary class="cursor-pointer font-semibold">{{ t('admin.pricingSync.rebuild.commits') }}</summary><div v-for="commit in selectedRun.channel_commits" :key="commit.channel_id" class="mt-3"><p>#{{ commit.channel_id }} · {{ formatTime(commit.at) }} · {{ t('admin.pricingSync.summaryRemoved', { count: commit.removed.length }) }}</p><pre class="mt-2 max-h-60 overflow-auto rounded-lg bg-gray-50 p-3 dark:bg-gray-800">{{ JSON.stringify(commit, null, 2) }}</pre></div></details>
          <div class="mt-5 flex flex-wrap items-center justify-between gap-3"><select v-model="detailFilter" aria-label="Detail filter" class="input w-44"><option value="all">{{ t('admin.pricingSync.allDetails') }}</option><option value="account">{{ t('admin.pricingSync.accounts') }}</option><option value="model">{{ t('admin.pricingSync.modelChanges') }}</option><option value="removed">{{ t('admin.pricingSync.rebuild.removalFilter') }}</option><option value="issues">{{ t('admin.pricingSync.issues') }}</option></select><input v-model="detailSearch" class="input w-64" :placeholder="t('admin.pricingSync.search')" /></div>
          <div class="mt-3 max-h-[34rem] overflow-auto rounded-xl border border-gray-200 dark:border-gray-700">
            <table class="w-full text-left text-sm"><thead class="sticky top-0 bg-gray-50 text-xs text-gray-500 dark:bg-gray-800"><tr><th class="px-4 py-3">{{ t('admin.pricingSync.object') }}</th><th class="px-4 py-3">{{ t('admin.pricingSync.source') }}</th><th class="px-4 py-3">{{ t('admin.pricingSync.result') }}</th><th class="px-4 py-3">{{ t('admin.pricingSync.detail') }}</th></tr></thead><tbody class="divide-y divide-gray-100 dark:divide-gray-800"><tr v-for="(item, index) in filteredDetails" :key="index"><td class="px-4 py-3 align-top"><div class="font-medium">{{ item.model || item.name || '—' }}</div><div class="mt-1 text-xs text-gray-500">{{ item.platform }} {{ item.connection_type ? t(`admin.pricingSync.connections.${item.connection_type}`) : item.account_type }} {{ item.model ? ' · ' + item.name : '' }}</div></td><td class="px-4 py-3 align-top"><div>{{ sourceText(item.source) }}</div><div v-if="item.price_model && item.price_model !== item.model" class="mt-1 text-xs text-gray-500">{{ item.price_model }}</div></td><td class="px-4 py-3 align-top"><span class="sync-badge whitespace-nowrap" :class="badgeClass(item.status)">{{ statusText(item.status) }}</span></td><td class="max-w-xl px-4 py-3 align-top"><p class="leading-5">{{ item.message }}</p><button v-if="item.match" class="my-2 block text-xs font-medium text-indigo-700 hover:underline dark:text-indigo-300" @click="openAudit(item.match, item.model || '', item.name, `${statusText(item.status)} · ${item.message}`)">{{ t(`admin.pricingSync.audit.${item.match.method}`) }} · {{ t('admin.pricingSync.audit.view') }}</button><details v-if="item.before || item.after" class="mt-2 text-xs"><summary class="cursor-pointer text-blue-600 dark:text-blue-300">{{ t('admin.pricingSync.priceDetails') }}</summary><div class="mt-2 space-y-1 rounded-lg bg-gray-50 p-3 dark:bg-gray-800"><div v-for="field in priceFields" :key="field">{{ priceLabel(field) }}: {{ displayPrice(item.before?.[field], field, item.before?.billing_mode) }} → {{ item.after ? displayPrice(item.after[field], field, item.after.billing_mode) : t('admin.pricingSync.rebuild.noNewPrice') }}</div><div v-for="(tier, tierIndex) in (item.after?.intervals as Record<string, unknown>[] | undefined)" :key="tierIndex">{{ String(tier.tier_label || t('admin.pricingSync.tier', { index: tierIndex + 1 })) }}: {{ displayPrice(tier.input_price, 'input_price') }} / {{ displayPrice(tier.output_price, 'output_price') }} / {{ displayPrice(tier.per_request_price, 'per_request_price', item.after?.billing_mode) }}</div><details v-if="item.before" class="pt-2"><summary class="cursor-pointer">{{ t('admin.pricingSync.rebuild.beforeSnapshot') }}</summary><pre class="mt-2 max-h-48 overflow-auto">{{ JSON.stringify(item.before, null, 2) }}</pre></details></div></details></td></tr><tr v-if="!filteredDetails.length"><td colspan="4" class="p-8 text-center text-gray-500">{{ t('admin.pricingSync.noDetails') }}</td></tr></tbody></table>
          </div>
        </template>
      </section>

      <section id="sync-history" v-show="activeSection === 'history'" role="tabpanel" aria-labelledby="sync-tab-history" class="sync-card scroll-mt-36"><h2 class="text-lg font-bold">{{ t('admin.pricingSync.history') }}</h2><p class="mt-1 text-xs text-gray-500">{{ t('admin.pricingSync.historyHint') }}</p><form class="mt-4 flex flex-wrap items-center gap-2" @submit.prevent="historyRunID && selectRun(historyRunID)"><input v-model.number="historyRunID" type="number" min="1" step="1" class="input w-48" :placeholder="t('admin.pricingSync.audit.lookupHint')" :aria-label="t('admin.pricingSync.audit.lookupHint')" /><button type="submit" class="sync-action sync-action-neutral" :disabled="!historyRunID || !Number.isInteger(historyRunID) || historyRunID < 1">{{ t('admin.pricingSync.audit.lookup') }}</button></form><div class="mt-4 overflow-auto"><table class="w-full text-left text-sm"><thead class="text-xs text-gray-500"><tr><th class="p-3">{{ t('admin.pricingSync.time') }}</th><th class="p-3">{{ t('admin.pricingSync.trigger') }}</th><th class="p-3">{{ t('admin.pricingSync.result') }}</th><th class="p-3">{{ t('admin.pricingSync.changes') }}</th><th class="p-3">{{ t('admin.pricingSync.actions') }}</th></tr></thead><tbody class="divide-y divide-gray-100 dark:divide-gray-800"><tr v-for="run in runs" :key="run.id" :class="run.id === selectedRun?.id ? 'bg-blue-50/60 dark:bg-blue-950/20' : ''"><td class="p-3 whitespace-nowrap">#{{ run.id }} · {{ formatTime(run.started_at) }}<span class="mt-1 block text-xs text-gray-500">{{ elapsed(run) }}</span></td><td class="p-3">{{ t(`admin.pricingSync.triggers.${run.trigger}`) }}</td><td class="p-3"><span class="sync-badge whitespace-nowrap" :class="badgeClass(run.status)">{{ statusText(run.status) }}</span></td><td class="p-3">+{{ run.added }} / ↻{{ run.updated }} / −{{ run.removed || 0 }} · {{ t('admin.pricingSync.summaryWarnings', { count: run.warnings }) }}</td><td class="p-3"><button class="text-blue-600 hover:underline dark:text-blue-300" @click="selectRun(run.id)">{{ t('admin.pricingSync.view') }}</button><button v-if="run.status !== 'running' && run.warnings > 0 && savedConfig.enabled" class="ml-3 text-blue-600 hover:underline dark:text-blue-300" :disabled="busy || isRunning || dirty || stateStale" @click="openRun(false, run.scope)">{{ t('admin.pricingSync.resync') }}</button></td></tr><tr v-if="!runs.length"><td colspan="5" class="p-8 text-center text-gray-500">{{ t('admin.pricingSync.noRuns') }}</td></tr></tbody></table></div></section>
      </div>
      </div>
    </div>
    <PricingSyncRunDialog :show="runDialog" :preview="runPreview" :busy="busy" :config="savedConfig" :groups="groups" :groups-error="groupLoadError" :initial-scope="runScope" :error="runError" @close="runDialog = false" @submit="launch" @reload-groups="loadDirectoryGroups" />
    <PricingSyncMatchDialog :audit="visibleAudit" :model="auditSelection?.model || ''" :context="auditSelection?.context || ''" :run-id="auditSelection?.runID" :outcome="auditSelection?.outcome || ''" @close="auditSelection = null" />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { GROUP_PLATFORM_OPTIONS } from '@/constants/platforms'
import AppLayout from '@/components/layout/AppLayout.vue'
import PricingSyncMatchWorkspace from '@/components/admin/pricing-sync/PricingSyncMatchWorkspace.vue'
import PricingSyncRebuildSummary from '@/components/admin/pricing-sync/PricingSyncRebuildSummary.vue'
import PricingSyncAccountInspector from '@/components/admin/pricing-sync/PricingSyncAccountInspector.vue'
import '@/components/admin/pricing-sync/inspection.css'
import PricingSyncAliasWorkspace from '@/components/admin/pricing-sync/PricingSyncAliasWorkspace.vue'
import PricingSyncPolicyPanel from '@/components/admin/pricing-sync/PricingSyncPolicyPanel.vue'
import PricingSyncRunDialog from '@/components/admin/pricing-sync/PricingSyncRunDialog.vue'
import PricingSyncScopeSummary from '@/components/admin/pricing-sync/PricingSyncScopeSummary.vue'
import PricingSyncAISettings from '@/components/admin/pricing-sync/PricingSyncAISettings.vue'
import PricingSyncMatchDialog from '@/components/admin/pricing-sync/PricingSyncMatchDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { getAllIncludingInactive } from '@/api/admin/groups'
import { list as listAccounts } from '@/api/admin/accounts'
import type { AccountListItem } from '@/types'
import { pricingSyncAPI, type PricingSyncScope, type PricingSyncConfig, type PricingSyncRun, type PricingSyncDetail, type PricingSyncMatchAudit, type PricingSyncModelDiagnostic } from '@/api/admin/pricingSync'

const { t } = useI18n()
const appStore = useAppStore()
const sections = ['execution', 'accounts', 'matching', 'aliases', 'reviews', 'changes', 'settings', 'history'] as const
const sectionIcons = { execution: 'play', accounts: 'users', matching: 'search', aliases: 'link', reviews: 'check', changes: 'refresh', settings: 'cog', history: 'clock' } as const
const activeSection = ref<(typeof sections)[number]>('execution')
const contentPane = ref<HTMLElement | null>(null)
watch(activeSection, () => { if (contentPane.value) contentPane.value.scrollTop = 0 }, { flush: 'post' })
const settingSections = ['general', 'ai', 'calculation', 'protection'] as const
const settingSection = ref<(typeof settingSections)[number]>('general')
function moveTab(event: KeyboardEvent, values: readonly string[], current: string, select: (value: string) => void, prefix: string) {
  const index = values.indexOf(current); let next = index
  if (event.key === 'ArrowRight' || event.key === 'ArrowDown') next = (index + 1) % values.length
  else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') next = (index + values.length - 1) % values.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = values.length - 1
  else return
  event.preventDefault(); select(values[next]!); void nextTick(() => document.getElementById(`${prefix}${values[next]}`)?.focus())
}
function navigateSection(event: KeyboardEvent, section: string) { moveTab(event, sections, section, value => { activeSection.value = value as typeof activeSection.value }, 'sync-tab-') }
function navigateSettings(event: KeyboardEvent, section: string) { moveTab(event, settingSections, section, value => { settingSection.value = value as typeof settingSection.value }, 'setting-tab-') }
const defaults: PricingSyncConfig = { ai_retry_count: 3, ai_retry_interval_seconds: 10, probe_enabled: false, ai_enabled: false, ai_api_key_id: 0, ai_model: '', ai_owner_id: 0, enabled: false, interval_minutes: 360, group_ids: [], platforms: [], auto_create: true, update_existing: true, adopt_existing: false, locked_models: [], revision: 0, next_run_at: null }
const savedConfig = ref<PricingSyncConfig>({ ...defaults })
const draftBase = ref<PricingSyncConfig>({ ...defaults })
const form = ref<PricingSyncConfig>({ ...defaults })
const intervalValue = ref(6)
const intervalUnit = ref('hours')
const scope = ref('all')
const groupSearch = ref('')
const platformScope = ref('all')
const lockedText = ref('')
const directoryGroups = ref<{ id: number; name: string; platform?: string; status?: string }[]>([])
const groups = computed(() => directoryGroups.value.filter(group => !group.status || group.status === 'active'))
type LookupAccount = Pick<AccountListItem, 'id' | 'name' | 'platform' | 'type' | 'group_ids'>
const directoryAccounts = ref<LookupAccount[]>([])
const directoryAccountCache = ref(new Map<number, LookupAccount>())
const directoryLoading = ref(false)
const directoryError = ref('')
const directoryPage = ref(0)
const directoryTotal = ref(0)
const groupLoadError = ref(false)
let directoryRequest = 0
let directoryController: AbortController | undefined
let directoryTimer: ReturnType<typeof setTimeout> | undefined
const availablePlatforms = computed(() => [...new Set([...groups.value.map(group => group.platform || 'anthropic'), ...form.value.platforms])].sort())
const filteredGroups = computed(() => groups.value.filter(group => platformScope.value === 'all' || (platformScope.value === 'custom' ? form.value.platforms.includes(group.platform || 'anthropic') : (group.platform || 'anthropic') === platformScope.value)))
const searchedGroups = computed(() => filteredGroups.value.filter(group => `${group.name} ${group.id}`.toLowerCase().includes(groupSearch.value.trim().toLowerCase())))
const runs = ref<PricingSyncRun[]>([])
const selectedRun = ref<PricingSyncRun | null>(null)
const pinnedRunID = ref<number>()
const followLatest = ref(true)
const configReady = ref(false)
const runsReady = ref(false)
const configUpdated = ref<number>()
const runsUpdated = ref<number>()
const configError = ref('')
const runsError = ref('')
const detailError = ref('')
const stateReady = computed(() => configReady.value && runsReady.value)
const lastUpdated = computed(() => configUpdated.value !== undefined && runsUpdated.value !== undefined ? Math.min(configUpdated.value, runsUpdated.value) : undefined)
const refreshError = computed(() => configError.value || runsError.value)
const actionMessage = ref('')
const localStopping = ref<number>()
const runningRun = computed(() => runs.value.find(run => run.status === 'running'))
const isRunning = computed(() => Boolean(runningRun.value))
const completedSteps = computed(() => selectedRun.value?.steps.filter(step => step.status === 'success').length ?? 0)
const progressPercent = computed(() => selectedRun.value?.steps.length ? completedSteps.value / selectedRun.value.steps.length * 100 : 0)
const busy = ref(false)
const pendingAction = ref('')
const isStopping = computed(() => Boolean(runningRun.value && (pendingAction.value === 'stop' || runningRun.value.stop_requested_at || localStopping.value === runningRun.value.id)))
const runDialog = ref(false)
const runPreview = ref(true)
const runScope = ref<PricingSyncScope>()
const runError = ref('')
const refreshing = ref(false)
const error = ref('')
watch(error, value => { if (value && contentPane.value) contentPane.value.scrollTop = 0 }, { flush: 'post' })
watch(refreshError, value => { if (value && contentPane.value) contentPane.value.scrollTop = 0 }, { flush: 'post' })
const search = ref('')
const detailSearch = ref('')
const historyRunID = ref<number | undefined>()
const diagnosticGroup = ref('all')
const diagnosticAccount = ref('all')
const diagnosticSkipFilter = ref('all')
const diagnosticState = ref('all')
const detailFilter = ref('all')
const modelFilter = ref('all')
const matchFilter = ref('all')
const auditSelection = ref<{ audit: PricingSyncMatchAudit; model: string; context: string; outcome: string; runID?: number } | null>(null)
const visibleAudit = computed(() => {
  const selection = auditSelection.value
  if (!selection) return null
  if (selection.audit.status !== 'running' || selectedRun.value?.id !== selection.runID) return selection.audit
  if (!selectedRun.value) return selection.audit
  return selectedRun.value.details?.flatMap(d => [d.match, ...(d.models ?? []).map(m => m.match)]).find(a => a?.checked_at === selection.audit.checked_at && a?.requested_model === selection.audit.requested_model && a?.method === selection.audit.method) ?? selection.audit
})
function openAudit(audit: PricingSyncMatchAudit, model: string, context: string, outcome = '') { auditSelection.value = { audit, model, context, outcome, runID: selectedRun.value?.id } }
const diagnosticPage = ref(1)
const diagnosticPageSize = ref(10)
const clock = ref(Date.now())
let timer: ReturnType<typeof setInterval> | undefined
let configPromise: Promise<void> | undefined
let runsPromise: Promise<void> | undefined
let detailPromise: { id: number; task: Promise<void> } | undefined
let refreshSequence = 0
let selectionSequence = 0
let detailSequence = 0
let disposed = false
const minutes = computed(() => intervalValue.value * (intervalUnit.value === 'days' ? 1440 : intervalUnit.value === 'hours' ? 60 : 1))
const payload = computed<PricingSyncConfig>(() => ({ ...form.value, interval_minutes: minutes.value, group_ids: scope.value === 'all' ? [] : form.value.group_ids, platforms: platformScope.value === 'all' ? [] : platformScope.value === 'custom' ? form.value.platforms : [platformScope.value], locked_models: [...new Set(lockedText.value.split(/[\n,，]/).map(v => v.trim()).filter(Boolean))] }))
function editableKey(value: PricingSyncConfig) {
  const c = { ...defaults, ...value }
  return JSON.stringify({
    enabled: c.enabled, interval: c.interval_minutes, groups: [...new Set(c.group_ids)].sort((a, b) => a - b),
    platforms: [...new Set(c.platforms)].sort(), autoCreate: c.auto_create, update: c.update_existing,
    locked: [...new Set(c.locked_models)].sort(), probe: c.probe_enabled, ai: c.ai_enabled,
    key: c.ai_api_key_id, model: c.ai_model?.trim(), retries: c.ai_retry_count, retryInterval: c.ai_retry_interval_seconds
  })
}
const dirty = computed(() => editableKey(payload.value) !== editableKey(draftBase.value))
const configConflict = computed(() => dirty.value && draftBase.value.revision !== savedConfig.value.revision)
const configStale = computed(() => !configReady.value || Boolean(configError.value) || (configUpdated.value !== undefined && clock.value - configUpdated.value > 20000))
const stateStale = computed(() => configStale.value || !runsReady.value || Boolean(runsError.value) || (runsUpdated.value !== undefined && clock.value - runsUpdated.value > 20000))
const scheduleDue = computed(() => configReady.value && savedConfig.value.enabled && Boolean(savedConfig.value.next_run_at) && Date.parse(savedConfig.value.next_run_at!) <= clock.value)
const scheduleDelayed = computed(() => scheduleDue.value && !stateStale.value && !isRunning.value && clock.value - Date.parse(savedConfig.value.next_run_at!) > 60000)
const filteredDetails = computed(() => (selectedRun.value?.details ?? []).filter(d => (detailFilter.value === 'all' || d.kind === detailFilter.value || (detailFilter.value === 'removed' && ['removed', 'planned_remove'].includes(d.status)) || (detailFilter.value === 'issues' && ['warning', 'failed', 'skipped', 'undetermined', 'protected'].includes(d.status))) && `${d.name} ${d.model ?? ''} ${d.platform ?? ''} ${d.message}`.toLowerCase().includes(detailSearch.value.trim().toLowerCase())))
const accountDetails = computed(() => (selectedRun.value?.details ?? []).filter(d => d.kind === 'account'))
const diagnosticGroupOptions = computed(() => {
  const options = new Map(accountDetails.value.map(account => [diagnosticGroupKey(account), { id: diagnosticGroupKey(account), name: account.group_id ? `${account.group_name || t('admin.pricingSync.filterGroup')} #${account.group_id}` : t('admin.pricingSync.unknownGroup') }]))
  for (const group of directoryGroups.value) options.set(String(group.id), { id: String(group.id), name: `${group.name} #${group.id}${group.status === 'inactive' ? ` · ${t('admin.pricingSync.inactiveGroup')}` : ''}` })
  return [...options.values()]
})
const recordedGroupAccounts = computed(() => accountDetails.value.filter(account => diagnosticGroup.value === 'all' || diagnosticGroupKey(account) === diagnosticGroup.value))
const directorySelection = computed(() => {
  const accounts = new Map(directoryAccounts.value.map(account => [account.id, account]))
  const selected = directoryAccountCache.value.get(Number(diagnosticAccount.value))
  if (selected && (diagnosticGroup.value === 'all' || selected.group_ids?.includes(Number(diagnosticGroup.value)))) accounts.set(selected.id, selected)
  return [...accounts.values()]
})
const diagnosticAccountOptions = computed(() => {
  const options = new Map(recordedGroupAccounts.value.map(account => [diagnosticAccountKey(account), { id: diagnosticAccountKey(account), name: `${account.name}${account.account_id ? ` #${account.account_id}` : ''}` }]))
  for (const account of directorySelection.value) options.set(String(account.id), { id: String(account.id), name: `${account.name} #${account.id}` })
  return [...options.values()]
})
const groupAccounts = computed(() => {
  const records = [...recordedGroupAccounts.value]
  if (selectedRun.value && diagnosticGroup.value === 'all' && diagnosticAccount.value === 'all' && diagnosticState.value !== 'not_in_run' && !search.value.trim()) return records
  for (const account of directorySelection.value) {
    if (records.some(record => record.account_id === account.id)) continue
    const groupID = diagnosticGroup.value === 'all' ? undefined : Number(diagnosticGroup.value)
    records.push({ kind: 'account', status: 'not_in_run', account_id: account.id, name: account.name, platform: account.platform, account_type: account.type, group_id: groupID, group_name: directoryGroups.value.find(group => group.id === groupID)?.name, message: t('admin.pricingSync.noAccountFlow'), models: [] })
  }
  return records
})
const diagnosticExtraFilters = computed(() => [diagnosticState.value, diagnosticSkipFilter.value, modelFilter.value, matchFilter.value].filter(value => value !== 'all').length)
const diagnosticFiltersActive = computed(() => diagnosticGroup.value !== 'all' || diagnosticAccount.value !== 'all' || diagnosticState.value !== 'all' || diagnosticSkipFilter.value !== 'all' || modelFilter.value !== 'all' || matchFilter.value !== 'all' || Boolean(search.value))
const diagnosticAccounts = computed(() => groupAccounts.value.filter(account => {
  if (diagnosticAccount.value !== 'all' && diagnosticAccountKey(account) !== diagnosticAccount.value) return false
  if (diagnosticSkipFilter.value === 'skipped' && account.status !== 'skipped') return false
  if (diagnosticSkipFilter.value === 'not_skipped' && account.status === 'skipped') return false
  if (diagnosticState.value === 'skipped' && account.status !== 'skipped') return false
  if (diagnosticState.value === 'participated' && ['skipped', 'not_in_run'].includes(account.status)) return false
  if (diagnosticState.value === 'not_in_run' && account.status !== 'not_in_run') return false
  if (diagnosticState.value === 'attention' && !['warning', 'failed', 'skipped', 'not_in_run'].includes(account.status) && !accountModelIssueCount(account)) return false
  const accountMatches = accountSearchText(account).includes(search.value.trim().toLowerCase())
  return (accountMatches && modelFilter.value === 'all' && matchFilter.value === 'all') || filteredAccountModels(account).length > 0
}))
const diagnosticCounts = computed(() => { const models = diagnosticAccounts.value.flatMap(filteredAccountModels); const ready = models.filter(m => ['ready', 'preview', 'unchanged'].includes(m.status)).length; const skippedAccounts = diagnosticAccounts.value.filter(account => account.status === 'skipped').length; return { ready, issue: models.length - ready, skippedAccounts } })
const diagnosticTotalPages = computed(() => Math.max(1, Math.ceil(diagnosticAccounts.value.length / diagnosticPageSize.value)))
const pagedDiagnosticAccounts = computed(() => diagnosticAccounts.value.slice((diagnosticPage.value - 1) * diagnosticPageSize.value, diagnosticPage.value * diagnosticPageSize.value))
function diagnosticGroupKey(account: PricingSyncDetail) { return String(account.group_id ?? 'unknown') }
function diagnosticAccountKey(account: PricingSyncDetail) { return account.account_id ? String(account.account_id) : `name:${account.name}` }
function diagnosticRowKey(account: PricingSyncDetail) { return `${diagnosticGroupKey(account)}:${diagnosticAccountKey(account)}` }
const diagnosticRows = computed(() => pagedDiagnosticAccounts.value.map(account => ({ key: diagnosticRowKey(account), account, models: filteredAccountModels(account) })))
function accountSearchText(account: { name?: string; account_id?: number; group_name?: string; platform?: string; message?: string }) { return `${account.name ?? ''} ${account.account_id ?? ''} ${account.group_name ?? ''} ${account.platform ?? ''} ${account.message ?? ''} ${account.account_id ? directoryAccountCache.value.get(account.account_id)?.name ?? '' : ''}`.toLowerCase() }
function resetDiagnosticFilters() { diagnosticGroup.value = 'all'; diagnosticAccount.value = 'all'; diagnosticState.value = 'all'; diagnosticSkipFilter.value = 'all'; modelFilter.value = 'all'; matchFilter.value = 'all'; search.value = '' }
watch(diagnosticGroup, () => { diagnosticAccount.value = 'all'; void loadDirectoryAccounts() })
watch(search, () => {
  if (directoryTimer) clearTimeout(directoryTimer)
  // Invalidate the previous query immediately so slow results cannot replace a newer search.
  directoryRequest++; directoryController?.abort(); directoryAccounts.value = []; directoryTotal.value = 0; directoryPage.value = 0
  directoryTimer = setTimeout(() => { void loadDirectoryAccounts() }, 300)
})
watch(() => selectedRun.value?.id, resetDiagnosticFilters)
watch([diagnosticGroup, diagnosticAccount, diagnosticState, diagnosticSkipFilter, modelFilter, matchFilter, search, diagnosticPageSize, () => selectedRun.value?.id], () => { diagnosticPage.value = 1 })
watch(diagnosticTotalPages, total => { diagnosticPage.value = Math.min(diagnosticPage.value, total) })
const priceFields = ['input_price', 'output_price', 'cache_write_price', 'cache_write_1h_price', 'cache_write_12h_price', 'cache_read_price', 'image_input_price', 'image_output_price', 'per_request_price']
function hydrate(c: PricingSyncConfig) { const config = { ...defaults, ...c, platforms: c.platforms ?? [] }; savedConfig.value = JSON.parse(JSON.stringify(config)); draftBase.value = JSON.parse(JSON.stringify(config)); form.value = JSON.parse(JSON.stringify(config)); scope.value = c.group_ids.length ? 'selected' : 'all'; platformScope.value = config.platforms.length > 1 ? 'custom' : config.platforms[0] ?? 'all'; lockedText.value = c.locked_models.join('\n'); intervalUnit.value = c.interval_minutes % 1440 === 0 ? 'days' : c.interval_minutes % 60 === 0 ? 'hours' : 'minutes'; intervalValue.value = c.interval_minutes / (intervalUnit.value === 'days' ? 1440 : intervalUnit.value === 'hours' ? 60 : 1) }
function showError(e: unknown) { const response = e as { response?: { data?: { message?: string } }; message?: string }; error.value = response.response?.data?.message || response.message || t('admin.pricingSync.loadError') }
function showActionError(e: unknown) {
  showError(e)
  if (!(e as { response?: unknown }).response) error.value += ` · ${t('admin.pricingSync.lifecycle.requestUnconfirmed')}`
}
function invalidateRefresh() { refreshSequence++; configPromise = undefined; runsPromise = undefined; detailPromise = undefined }
function messageFrom(e: unknown) {
  const response = e as { response?: { data?: { message?: string } }; message?: string }
  return response.response?.data?.message || response.message || t('admin.pricingSync.loadError')
}
function confirmConfig() { configReady.value = true; configUpdated.value = Date.now(); configError.value = '' }
function refreshConfig(): Promise<void> {
  if (configPromise) return configPromise
  const request = refreshSequence
  const task = (async () => {
    try {
      const c = await pricingSyncAPI.getConfig()
      if (disposed || request !== refreshSequence) return
      if (c.revision >= savedConfig.value.revision) {
        if (!dirty.value && !busy.value) hydrate(c)
        else savedConfig.value = { ...defaults, ...c }
      }
      confirmConfig()
    } catch (e) { if (!disposed && request === refreshSequence) configError.value = messageFrom(e) }
  })()
  configPromise = task
  void task.finally(() => { if (configPromise === task) configPromise = undefined })
  return task
}
function refreshDetail(id: number): Promise<void> {
  if (detailPromise?.id === id) return detailPromise.task
  const request = refreshSequence
  const selected = selectionSequence
  const detailRequest = ++detailSequence
  const task = (async () => {
    try {
      const detail = await pricingSyncAPI.getRun(id)
      if (disposed || request !== refreshSequence || selected !== selectionSequence || detailRequest !== detailSequence) return
      selectedRun.value = detail; detailError.value = ''
    } catch (e) {
      if (!disposed && request === refreshSequence && selected === selectionSequence && detailRequest === detailSequence) detailError.value = messageFrom(e)
    }
  })()
  detailPromise = { id, task }
  void task.finally(() => { if (detailPromise?.task === task) detailPromise = undefined })
  return task
}
function refreshRuns(): Promise<void> {
  if (runsPromise) return runsPromise
  const request = refreshSequence
  const task = (async () => {
    try {
      const history = await pricingSyncAPI.listRuns()
      if (disposed || request !== refreshSequence) return
      const stoppingID = localStopping.value ?? (runningRun.value?.stop_requested_at ? runningRun.value.id : undefined)
      runs.value = history
      if (stoppingID && history.some(run => run.id === stoppingID && run.status !== 'running')) actionMessage.value = t('admin.pricingSync.lifecycle.stopFinished')
      if (!history.some(run => run.id === localStopping.value && run.status === 'running')) localStopping.value = undefined
      const id = followLatest.value ? history[0]?.id : pinnedRunID.value
      // Large execution details must never delay configuration or control-state polling.
      if (id) void refreshDetail(id)
      runsReady.value = true; runsUpdated.value = Date.now(); runsError.value = ''
    } catch (e) { if (!disposed && request === refreshSequence) runsError.value = messageFrom(e) }
  })()
  runsPromise = task
  void task.finally(() => { if (runsPromise === task) runsPromise = undefined })
  return task
}
function refresh(): Promise<void> {
  if (disposed || pendingAction.value === 'save' || pendingAction.value === 'pause') return Promise.resolve()
  return Promise.all([refreshConfig(), refreshRuns()]).then(() => {})
}
async function refreshManually() {
  refreshing.value = true
  // Directory lookups have their own loading/error state and must not hold up run controls.
  void loadDirectoryGroups(); void loadDirectoryAccounts()
  try { await refresh() } finally { refreshing.value = false }
}
async function loadDirectoryGroups() {
  try { directoryGroups.value = await getAllIncludingInactive(); groupLoadError.value = false } catch { groupLoadError.value = true }
}
async function loadDirectoryAccounts(append = false) {
  if (disposed) return
  if (directoryTimer) { clearTimeout(directoryTimer); directoryTimer = undefined }
  const request = ++directoryRequest
  directoryController?.abort(); directoryController = new AbortController()
  const page = append ? directoryPage.value + 1 : 1
  if (!append) { directoryAccounts.value = []; directoryPage.value = 0; directoryTotal.value = 0 }
  if (diagnosticGroup.value === 'unknown') { directoryLoading.value = false; directoryError.value = ''; return }
  directoryLoading.value = true; directoryError.value = ''
  try {
    const result = await listAccounts(page, 50, { lite: '1', include_scheduler_score: '0', ...(diagnosticGroup.value !== 'all' && diagnosticGroup.value !== 'unknown' ? { group: diagnosticGroup.value } : {}), ...(search.value.trim() ? { search: search.value.trim() } : {}) }, { signal: directoryController.signal })
    if (disposed || request !== directoryRequest) return
    // Keep only display fields; do not retain credential or extra account data.
    const items = result.items.map(({ id, name, platform, type, group_ids }) => ({ id, name, platform, type, group_ids }))
    directoryAccounts.value = [...new Map([...(append ? directoryAccounts.value : []), ...items].map(account => [account.id, account])).values()]
    for (const account of items) directoryAccountCache.value.set(account.id, account)
    directoryPage.value = result.page; directoryTotal.value = result.total
  } catch {
    if (!disposed && request === directoryRequest) directoryError.value = t('admin.pricingSync.directoryLoadError')
  } finally { if (request === directoryRequest) directoryLoading.value = false }
}
function acceptSaved(saved: PricingSyncConfig, submitted: PricingSyncConfig) {
  if (editableKey(payload.value) === editableKey(submitted)) hydrate(saved)
  else {
    savedConfig.value = { ...defaults, ...saved }; draftBase.value = { ...defaults, ...saved }
    form.value.revision = saved.revision; form.value.ai_owner_id = saved.ai_owner_id
  }
  confirmConfig()
}
async function saveSettings() {
  if (busy.value || configConflict.value || configStale.value) return
  if (!Number.isInteger(payload.value.ai_retry_count) || payload.value.ai_retry_count! < 0 || payload.value.ai_retry_count! > 10 || !Number.isInteger(payload.value.ai_retry_interval_seconds) || payload.value.ai_retry_interval_seconds! < 1 || payload.value.ai_retry_interval_seconds! > 300) {
    error.value = t('admin.pricingSync.retry.invalid'); activeSection.value = 'settings'; settingSection.value = 'ai'; return
  }
  if (!Number.isInteger(minutes.value) || minutes.value < 1 || minutes.value > 525600) { error.value = t('admin.pricingSync.invalidInterval'); return }
  if (payload.value.ai_enabled && (!payload.value.ai_api_key_id || !payload.value.ai_model?.trim())) { error.value = t('admin.pricingSync.ai.required'); return }
  if (scope.value === 'selected' && !payload.value.group_ids.length) { error.value = t('admin.pricingSync.selectGroup'); return }
  const submitted = JSON.parse(JSON.stringify(payload.value)) as PricingSyncConfig
  const wasRunning = isRunning.value
  let unconfirmed = false
  busy.value = true; pendingAction.value = 'save'; actionMessage.value = ''; invalidateRefresh()
  try {
    const saved = await pricingSyncAPI.saveConfig(submitted)
    invalidateRefresh()
    acceptSaved(saved, submitted)
    if (runningRun.value) localStopping.value = runningRun.value.id
    appStore.showSuccess(t('admin.pricingSync.saved'))
    actionMessage.value = t(wasRunning ? 'admin.pricingSync.lifecycle.savedStopping' : 'admin.pricingSync.lifecycle.savedScheduled')
    error.value = ''
  } catch (e) { showActionError(e); unconfirmed = !(e as { response?: unknown }).response }
  finally {
    busy.value = false; pendingAction.value = ''; await refreshConfig(); void refreshRuns()
    if (unconfirmed && configReady.value && !configError.value && editableKey(savedConfig.value) === editableKey(submitted)) {
      // A lost response does not mean a committed save failed. Reconcile from
      // the server while retaining any edits made after the request was sent.
      acceptSaved(savedConfig.value, submitted)
      error.value = ''; actionMessage.value = t('admin.pricingSync.lifecycle.saveConfirmed')
    }
  }
}
function openRun(preview: boolean, scope?: PricingSyncScope) { runPreview.value = preview; runScope.value = scope; runError.value = ''; runDialog.value = true }
async function launch(scope?: PricingSyncScope) {
  if (busy.value || stateStale.value) return
  if (isRunning.value || dirty.value || (!runPreview.value && !savedConfig.value.enabled)) {
    runError.value = t(isRunning.value ? 'admin.pricingSync.lifecycle.runConflict' : dirty.value ? 'admin.pricingSync.redesign.actionBlockedDirty' : 'admin.pricingSync.redesign.actionBlockedDisabled'); return
  }
  busy.value = true; pendingAction.value = runPreview.value ? 'preview' : 'run'; runError.value = ''; actionMessage.value = ''
  try {
    const run = runPreview.value ? await pricingSyncAPI.preview(scope) : await pricingSyncAPI.run(scope)
    invalidateRefresh(); selectionSequence++; followLatest.value = true; runs.value = [run, ...runs.value.filter(item => item.id !== run.id)]; selectedRun.value = run; activeSection.value = 'execution'; runDialog.value = false; await refresh()
  } catch (e) { showActionError(e); runError.value = error.value; await refresh() }
  finally { busy.value = false; pendingAction.value = '' }
}
async function stopRun() {
  const run = runningRun.value
  if (!run || busy.value || isStopping.value || stateStale.value) return
  busy.value = true; pendingAction.value = 'stop'; actionMessage.value = ''; invalidateRefresh()
  try {
    await pricingSyncAPI.cancel(run.id)
    localStopping.value = run.id
    actionMessage.value = t('admin.pricingSync.lifecycle.stopAccepted')
    error.value = ''; await refresh()
  } catch (e) { showActionError(e); await refresh() }
  finally { busy.value = false; pendingAction.value = '' }
}
async function pauseAutomation() {
  if (busy.value || configStale.value) return
  busy.value = true; pendingAction.value = 'pause'; actionMessage.value = ''; invalidateRefresh()
  try {
    const saved = await pricingSyncAPI.pause()
    invalidateRefresh()
    const hadDraft = dirty.value
    if (hadDraft) {
      savedConfig.value = { ...defaults, ...saved }
      if (editableKey({ ...draftBase.value, enabled: false }) === editableKey(saved)) {
        draftBase.value = { ...defaults, ...saved }; form.value.revision = saved.revision
        form.value.ai_owner_id = saved.ai_owner_id
      }
      form.value.enabled = false
    } else hydrate(saved)
    confirmConfig()
    actionMessage.value = t('admin.pricingSync.lifecycle.pauseAccepted')
    error.value = ''
  } catch (e) { showActionError(e) }
  finally { busy.value = false; pendingAction.value = ''; void refresh() }
}
async function selectRun(id: number, follow = false) {
  const request = ++selectionSequence
  detailSequence++; detailPromise = undefined; detailError.value = ''
  followLatest.value = follow
  pinnedRunID.value = follow ? undefined : id
  try {
    const record = await pricingSyncAPI.getRun(id)
    if (!disposed && request === selectionSequence) { selectedRun.value = record; error.value = '' }
  } catch (e) { if (!disposed && request === selectionSequence) showError(e) }
}
function returnToLatest() {
  followLatest.value = true
  const id = runs.value[0]?.id
  if (id) void selectRun(id, true)
}
function toggleGroup(id: number) { form.value.group_ids = form.value.group_ids.includes(id) ? form.value.group_ids.filter(v => v !== id) : [...form.value.group_ids, id] }
function platformLabel(platform: string) { return GROUP_PLATFORM_OPTIONS.find(option => option.value === platform)?.label || platform }
function formatTime(value?: string | null) { if (!value || Number.isNaN(Date.parse(value)) || new Date(value).getUTCFullYear() < 2000) return '—'; return `${new Date(value).toLocaleString(undefined, { timeZone: 'Asia/Shanghai', hour12: false })} (UTC+8)` }
function elapsed(run: PricingSyncRun) { const seconds = Math.max(0, Math.floor(((run.finished_at ? Date.parse(run.finished_at) : clock.value) - Date.parse(run.started_at)) / 1000)); return `${Math.floor(seconds / 60)}m ${seconds % 60}s` }
function statusText(value: string) { return value === 'not_in_run' ? t('admin.pricingSync.filterNoFlow') : t(`admin.pricingSync.status.${value}`) }
function sourceText(value?: string) { return value ? t(`admin.pricingSync.sources.${value}`) : '—' }
function accountModelIssueCount(account: { models?: { status: string }[] }) { return account.models?.filter(m => !['ready', 'preview', 'unchanged'].includes(m.status)).length ?? 0 }
function filteredAccountModels(account: { name?: string; account_id?: number; group_name?: string; platform?: string; models?: PricingSyncModelDiagnostic[] }) { return (account.models ?? []).filter(m => { const filterMatches = modelFilter.value === 'all' || (modelFilter.value === 'ready' ? ['ready', 'preview', 'unchanged'].includes(m.status) : modelFilter.value === 'issue' ? !['ready', 'preview', 'unchanged'].includes(m.status) : m.status === modelFilter.value); return filterMatches && (matchFilter.value === 'all' || (matchFilter.value === 'unresolved' ? m.match?.status !== 'matched' : m.match?.method === matchFilter.value)) && `${accountSearchText(account)} ${m.model} ${m.price_model ?? ''} ${m.reason}`.toLowerCase().includes(search.value.trim().toLowerCase()) }) }
function badgeClass(value: string) { if (['completed', 'success', 'added', 'updated', 'unchanged', 'ready'].includes(value)) return 'sync-good'; if (['failed', 'interrupted', 'warning', 'completed_with_warnings', 'removed', 'undetermined', 'upstream_missing', 'no_price', 'account_filtered', 'probe_failed', 'not_written', 'skipped', 'locked', 'protected'].includes(value)) return 'sync-warn'; if (['running', 'preview', 'checking', 'matched'].includes(value)) return 'sync-blue'; return 'sync-muted' }
function dotClass(value: string) { if (value === 'success') return 'bg-emerald-500'; if (value === 'running') return 'animate-pulse bg-blue-500'; if (['failed', 'interrupted'].includes(value)) return 'bg-red-500'; return 'bg-gray-300 dark:bg-gray-600' }
function priceLabel(field: string) { return t(`admin.pricingSync.priceFields.${field}`) }
function displayPrice(value: unknown, field: string, billingMode?: unknown) { if (field === 'per_request_price' && typeof value === 'number') return `$${value}/${billingMode === 'video' ? t('admin.pricingSync.perSecond') : billingMode === 'image' ? t('admin.pricingSync.perImage') : t('admin.pricingSync.perRequest')}`; if (typeof value === 'number') return value === 0 ? '$0' : `$${Number((value * 1000000).toPrecision(8))}/1M`; return '—' }
onMounted(() => { void Promise.all([loadDirectoryGroups(), loadDirectoryAccounts(), refresh()]); timer = setInterval(() => { clock.value = Date.now(); void refresh() }, 4000) })
onUnmounted(() => { disposed = true; directoryController?.abort(); if (directoryTimer) clearTimeout(directoryTimer); if (timer) clearInterval(timer) })
</script>

<style scoped>
.sync-workspace { @apply grid h-full min-h-0 w-full gap-3; grid-template-rows: auto minmax(0, 1fr); }
.sync-toolbar { @apply flex flex-wrap items-center justify-between gap-x-4 gap-y-2; }
.sync-toolbar-actions { @apply flex flex-wrap items-center gap-2; }
.sync-toolbar-actions .sync-action { @apply min-h-9 rounded-lg px-3 py-2 text-xs; }
.sync-summary { @apply mt-2 flex min-w-0 items-center justify-between gap-3 border-t border-gray-100 pt-2 text-xs text-gray-500 dark:border-gray-800; }
.sync-summary-values { @apply flex min-w-0 items-center gap-4 overflow-x-auto whitespace-nowrap; scrollbar-width: thin; }
.sync-summary-values strong { @apply font-medium text-gray-700 dark:text-gray-200; }
.sync-body { @apply grid min-h-0 min-w-0 gap-3 lg:grid-cols-[156px_minmax(0,1fr)]; grid-template-rows: auto minmax(0, 1fr); }
.sync-navigation { @apply flex min-h-0 min-w-0 gap-1 overflow-x-auto rounded-xl border border-gray-200 bg-white p-1.5 shadow-sm dark:border-gray-700 dark:bg-gray-900 lg:flex-col lg:overflow-y-auto; scrollbar-width: thin; }
.sync-nav-item { @apply flex min-h-9 shrink-0 items-center justify-between gap-2 whitespace-nowrap rounded-lg px-3 py-2 text-xs font-medium text-gray-500 transition hover:bg-gray-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-blue-500 dark:text-gray-400 dark:hover:bg-gray-800; }
.sync-content { @apply min-h-0 min-w-0 overflow-y-auto overscroll-contain rounded-xl; scrollbar-gutter: stable; scroll-padding-top: 0.75rem; }
.sync-content:focus-visible { @apply outline-none ring-2 ring-inset ring-blue-500; }
@media (min-width: 1024px) { .sync-body { grid-template-rows: minmax(0, 1fr); } }
.sync-nav-active { @apply bg-blue-50 font-semibold text-blue-700 hover:bg-blue-50 dark:bg-blue-950/40 dark:text-blue-300 dark:hover:bg-blue-950/40; }
.sync-card { @apply rounded-xl border border-gray-200 bg-white p-4 text-gray-900 shadow-sm dark:border-gray-800 dark:bg-gray-900 dark:text-gray-100 lg:p-5; }
.sync-action { @apply inline-flex min-h-10 items-center justify-center gap-2 rounded-xl border px-4 py-2.5 text-sm font-semibold shadow-sm transition-colors; }
.sync-action-primary { @apply border-blue-600 bg-blue-600 text-white hover:border-blue-700 hover:bg-blue-700 dark:border-blue-500 dark:bg-blue-500 dark:hover:bg-blue-600; }
.sync-action-preview { @apply border-blue-200 bg-blue-50 text-blue-700 hover:border-blue-300 hover:bg-blue-100 dark:border-blue-800 dark:bg-blue-950/40 dark:text-blue-200 dark:hover:bg-blue-900/60; }
.sync-action-stop { @apply border-red-200 bg-red-50 text-red-700 hover:border-red-300 hover:bg-red-100 dark:border-red-900 dark:bg-red-950/30 dark:text-red-300 dark:hover:bg-red-900/50; }
.sync-action-neutral { @apply border-gray-200 bg-white text-gray-600 hover:bg-gray-50 dark:border-gray-700 dark:bg-gray-900 dark:text-gray-300 dark:hover:bg-gray-800; }
.sync-hero { @apply relative border-blue-100 bg-white !px-4 !py-3 dark:border-gray-800 dark:bg-gray-900; }
.sync-settings > div:first-child { @apply sticky top-0 z-10 border-b border-gray-100 bg-white/95 pb-3 pt-1 backdrop-blur dark:border-gray-800 dark:bg-gray-900/95; }
#setting-panel-general > div:first-child > label, #setting-panel-general > div:first-child > div { @apply rounded-xl border border-gray-100 bg-gray-50/70 p-4 dark:border-gray-800 dark:bg-gray-800/40; }
.sync-card button { @apply transition duration-150 disabled:cursor-not-allowed disabled:opacity-50; }
.sync-card button:focus-visible, .sync-card summary:focus-visible { @apply outline-none ring-2 ring-blue-500 ring-offset-2 dark:ring-offset-gray-900; }
.sync-card summary::marker { color: #64748b; }
.sync-card details[open] > summary { @apply text-blue-700 dark:text-blue-300; }
.sync-badge { @apply inline-flex rounded-full px-2.5 py-1 text-xs font-medium; }
.sync-good { @apply bg-emerald-50 text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300; }
.sync-warn { @apply bg-amber-50 text-amber-800 dark:bg-amber-950/40 dark:text-amber-200; }
.sync-blue { @apply bg-blue-50 text-blue-700 dark:bg-blue-950/40 dark:text-blue-200; }
.sync-muted { @apply bg-gray-100 text-gray-600 dark:bg-gray-800 dark:text-gray-300; }
.sync-stat { @apply rounded-xl border border-gray-100 bg-white/80 p-4 dark:border-gray-800 dark:bg-gray-800/70; }
.sync-stat span { @apply block text-xs text-gray-500; }
.sync-stat strong { @apply mt-2 block text-lg font-semibold tracking-tight; }
</style>
