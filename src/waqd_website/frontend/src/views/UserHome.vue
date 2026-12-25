<template>
  <div class="scroll-container">
    <div class="hero hero-bg-main min-h-screen snap-section relative">
      <div class="hero-overlay bg-opacity-60"></div>
      <div class="hero-content flex-col max-w-7xl w-full px-4 sm:px-6 lg:px-8 relative z-10">
        <div
          class="w-full glass rounded-box p-4 sm:p-6 lg:p-8 bg-secondary/80 backdrop-blur-sm text-center lg:text-left">
          <h1 class="text-3xl sm:text-4xl lg:text-5xl font-bold">{{
            t('home_welcome_back', { username }) }}</h1>
        </div>

        <div
          class="grid w-full gap-4 mt-4 sm:mt-6 lg:grid-cols-[minmax(0,1.1fr)_minmax(320px,0.9fr)] lg:gap-6">
          <!-- Devices: second on mobile, left on desktop -->
          <div
            class="order-2 lg:order-1 glass rounded-box p-4 sm:p-6 lg:p-8 bg-primary/80 backdrop-blur-sm max-w-full text-center lg:text-left">
            <p class="py-2 sm:py-4 text-base sm:text-lg">
              {{ t('home_manage_devices') }}
              <a class="link text-purple-300"
                href="https://github.com/goszpeti/weather_air_quality_device">
                WAQD
              </a>
              {{ t('home_manage_devices_desc') }}
            </p>
            <div class="mt-2">
              <DeviceCard v-if="homeDevice" :device="homeDevice" :show-management-actions="false"
                @connect="connectToDevice" />
              <router-link v-else to="/rest/devices" class="btn btn-secondary btn-md sm:btn-lg">
                <svg xmlns="http://www.w3.org/2000/svg" class="h-6 w-6 mr-2" viewBox="0 0 20 20"
                  fill="currentColor">
                  <path
                    d="M3 4a1 1 0 011-1h12a1 1 0 011 1v2a1 1 0 01-1 1H4a1 1 0 01-1-1V4zM3 10a1 1 0 011-1h6a1 1 0 011 1v6a1 1 0 01-1 1H4a1 1 0 01-1-1v-6zM14 9a1 1 0 00-1 1v6a1 1 0 001 1h2a1 1 0 001-1v-6a1 1 0 00-1-1h-2z" />
                </svg>
                {{ t('home_go_to_devices') }}
              </router-link>
              <router-link v-if="homeDevice" to="/rest/devices"
                class="btn btn-secondary btn-md sm:btn-lg mt-4 w-full">
                {{ t('home_show_more_devices') }}
              </router-link>
            </div>
          </div>

          <!-- Weather: first on mobile, right on desktop -->
          <div
            class="order-1 lg:order-2 glass rounded-box p-4 sm:p-6 bg-base-100/90 backdrop-blur-sm max-w-full text-base-content shadow-2xl">
            <div class="flex items-start justify-between gap-3">
              <div>
                <p class="text-xs font-semibold uppercase tracking-[0.24em] opacity-70">
                  {{ t('current_weather') }}</p>
                <h2 class="mt-2 text-2xl sm:text-3xl font-bold">{{
                  t('home_weather_today') }}</h2>
                <p class="mt-2 text-sm sm:text-base opacity-80">{{
                  homeLocation ? formatLocationLabel(homeLocation) :
                    t('home_weather_needs_location') }}</p>
              </div>
            </div>

            <div v-if="currentWeather" class="mt-5 space-y-4">
              <div class="flex items-center gap-4">
                <img v-if="currentWeather.icon"
                  :src="`/static/weather_icons/${currentWeather.icon}.svg`"
                  :alt="currentWeather.main" class="h-16 w-16 brightness-0 invert-0 weather-icon" />
                <div>
                  <h3 class="text-4xl font-bold">{{ currentWeather.temp.toFixed(1)
                  }}°C</h3>
                  <p class="text-base opacity-80">{{
                    translateWeatherCondition(currentWeather) }}</p>
                  <p v-if="currentWeather.apparent_temperature !== undefined"
                    class="text-sm sm:text-base opacity-75">
                    {{ t('feels_like') }}: {{ currentWeather.apparent_temperature.toFixed(1) }}°C
                  </p>
                </div>
              </div>

              <div class="grid grid-cols-1 gap-3 text-sm">
                <div class="rounded-box bg-base-300 p-3">
                  <div class="flex items-center gap-3">
                    <svg class="h-6 w-6 flex-none text-info" aria-hidden="true">
                      <use :href="raindropIconUrl" fill="currentColor" />
                    </svg>
                    <div class="min-w-0">
                      <p class="text-xs uppercase tracking-[0.16em] opacity-60">
                        {{
                          t('humidity') }}</p>
                      <p class="mt-1 text-lg font-semibold">{{
                        currentWeather.humidity.toFixed(0) }}%</p>
                    </div>
                  </div>
                </div>
                <div class="rounded-box bg-base-300 p-3">
                  <div class="flex items-center gap-3">
                    <svg class="h-6 w-6 flex-none text-accent" aria-hidden="true"
                      :style="{ transform: `rotate(${((currentWeather.wind_deg ?? 0) + 180) % 360}deg)`, transformOrigin: 'center' }">
                      <use :href="windDegIconUrl" fill="currentColor" />
                    </svg>
                    <div class="min-w-0">
                      <p class="text-xs uppercase tracking-[0.16em] opacity-60">
                        {{
                          t('wind') }}</p>
                      <p class="mt-1 text-lg font-semibold">{{
                        (currentWeather.wind_speed * 3.6).toFixed(1) }} km/h
                      </p>
                    </div>
                  </div>
                </div>
                <div class="rounded-box bg-base-300 p-3">
                  <div class="flex items-center gap-3">
                    <svg class="h-6 w-6 flex-none text-secondary" aria-hidden="true">
                      <use :href="pressureIconUrl" fill="currentColor" />
                    </svg>
                    <div class="min-w-0">
                      <p class="text-xs uppercase tracking-[0.16em] opacity-60">
                        {{
                          t('pressure') }}</p>
                      <p class="mt-1 text-lg font-semibold">{{
                        currentWeather.pressure_sea_level?.toFixed(0) }} hPa</p>
                    </div>
                  </div>
                </div>
                <div class="rounded-box bg-base-300 p-3">
                  <div class="flex items-center gap-3">
                    <svg class="h-6 w-6 flex-none text-base-content/50" aria-hidden="true">
                      <use :href="cloudsIconUrl" fill="currentColor" />
                    </svg>
                    <div class="min-w-0">
                      <p class="text-xs uppercase tracking-[0.16em] opacity-60">
                        {{
                          t('weather_clouds') }}</p>
                      <p class="mt-1 text-lg font-semibold">{{
                        currentWeather.clouds.toFixed(0) }}%</p>
                    </div>
                  </div>
                </div>
              </div>

              <div class="flex flex-col gap-3 sm:flex-row">
                <button class="btn btn-secondary" type="button"
                  :disabled="isLoadingWeather || !homeLocation" @click="refreshWeather(true)">
                  {{ t('home_weather_refresh') }}
                </button>
                <router-link to="/rest/weather" class="btn btn-outline">
                  {{ t('home_weather_details') }}
                </router-link>
              </div>
            </div>

            <div v-else
              class="mt-4 rounded-box border border-dashed border-base-300 bg-base-200/60 p-4 text-sm opacity-80">
              {{ t('home_weather_needs_location') }}
              <div class="mt-3">
                <router-link to="/rest/weather" class="btn btn-secondary btn-sm">
                  {{ t('home_weather_manage') }}
                </router-link>
              </div>
            </div>
          </div>

          <!-- Saved locations: full width on desktop, below weather on mobile -->
          <div class="order-4 lg:col-start-2">
            <SavedLocationsCard />
          </div>

          <!-- Widget settings: right column row 2 on desktop, below devices on mobile -->
          <div v-if="Capacitor.isNativePlatform()"
            class="order-3 lg:col-start-2 glass rounded-box p-4 sm:p-6 bg-base-100/90 backdrop-blur-sm text-base-content shadow-2xl">
            <p class="text-xs font-semibold uppercase tracking-[0.24em] opacity-70">
              Widget</p>
            <div class="mt-3 flex flex-col gap-4">
              <p class="text-sm opacity-70">The widget uses your GPS location to show
                current weather on your home screen.</p>
              <div v-if="effectiveWidgetStatus" class="rounded-box border border-dashed p-3 text-xs"
                :class="effectiveWidgetStatus.ok
                  ? 'border-success/40 bg-success/10'
                  : 'border-warning/50 bg-warning/10'">
                <p class="font-semibold uppercase tracking-[0.16em] opacity-60 mb-1">
                  {{ effectiveWidgetStatus.ok ? 'Widget updated' : 'Widget needs attention' }}</p>
                <p class="opacity-90">{{ widgetStatusText }}</p>
                <button v-if="widgetStatusAction" class="btn btn-sm mt-2 btn-warning" type="button"
                  @click="widgetStatusAction.handler">
                  {{ widgetStatusAction.label }}
                </button>
              </div>
              <div v-if="showBackgroundPermissionWarning"
                class="rounded-box border border-dashed border-warning/50 bg-warning/10 p-3 text-xs">
                <p class="font-semibold uppercase tracking-[0.16em] opacity-60 mb-1">
                  Background refresh off</p>
                <p class="opacity-90">The widget can't refresh in the background until
                  you allow location "All the time".</p>
                <button class="btn btn-sm btn-warning mt-2" type="button"
                  @click="openBackgroundPermissionSettings">
                  Open settings
                </button>
              </div>
              <div>
                <p class="text-sm opacity-70 mb-2">Style</p>
                <div class="join">
                  <button class="btn btn-sm join-item"
                    :class="widgetStyle === 'simple' ? 'btn-neutral' : 'btn-ghost'"
                    @click="setWidgetStyle('simple')">
                    {{ t('simple') || 'Simple' }}
                  </button>
                  <button class="btn btn-sm join-item"
                    :class="widgetStyle === 'forecast' ? 'btn-neutral' : 'btn-ghost'"
                    @click="setWidgetStyle('forecast')">
                    {{ t('weekly_weather_forecast') || 'Forecast' }}
                  </button>
                </div>
              </div>
              <div>
                <p class="text-sm opacity-70 mb-2">{{ t('temperature_mode') }}</p>
                <div class="join">
                  <button class="btn btn-sm join-item"
                    :class="widgetTemperatureMode === 'real' ? 'btn-neutral' : 'btn-ghost'"
                    @click="setWidgetTemperatureMode('real')">
                    {{ t('temperature_real') }}
                  </button>
                  <button class="btn btn-sm join-item"
                    :class="widgetTemperatureMode === 'feels_like' ? 'btn-neutral' : 'btn-ghost'"
                    @click="setWidgetTemperatureMode('feels_like')">
                    {{ t('temperature_feels_like') }}
                  </button>
                </div>
              </div>
              <div>
                <p class="text-sm opacity-70 mb-2">Location</p>
                <div class="join">
                  <button class="btn btn-sm join-item"
                    :class="locationMode === 'gps' ? 'btn-neutral' : 'btn-ghost'"
                    @click="setLocationMode('gps')">
                    Only GPS
                  </button>
                  <button class="btn btn-sm join-item"
                    :class="locationMode === 'selectable' ? 'btn-neutral' : 'btn-ghost'"
                    @click="setLocationMode('selectable')">
                    Selectable (arrows)
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Capacitor } from '@capacitor/core'
import { App } from '@capacitor/app'
import { Preferences } from '@capacitor/preferences'
import { NativeSettings, AndroidSettings } from 'capacitor-native-settings'
import { LocationPermission } from '../capacitor/locationPermission'
import { useTranslation } from '../composables/useTranslation'
import { useUser } from '../composables/useUser'
import { useWebsiteWeather, type WeatherLocationPayload } from '../composables/useWebsiteWeather'
import { useWeather } from '../composables/useWeather'
import DeviceCard from '../components/DeviceCard.vue'
import SavedLocationsCard from '../components/SavedLocationsCard.vue'
import type { Device } from '../types/device'

const router = useRouter()
const { t } = useTranslation()

const raindropIconUrl = '/static/weather_icons/wi-raindrops.svg#Layer_1'
const windDegIconUrl = '/static/weather_icons/wi-wind-deg.svg#Layer_1'
const pressureIconUrl = '/static/weather_icons/wi-barometer.svg#Layer_1'
const cloudsIconUrl = '/static/weather_icons/wi-cloudy.svg#Layer_1'

const { isLoggedIn, username, fetchUserInfo, isLoading: isUserLoading } = useUser()
const { setWeatherData } = useWeather()
const {
  homeLocation,
  currentLocation,
  currentWeather,
  cached,
  isLoadingWeather,
  widgetStyle,
  widgetTemperatureMode,
  locationMode,
  loadSavedLocation,
  loadWeather,
  setWidgetStyle,
  setWidgetTemperatureMode,
  setLocationMode
} = useWebsiteWeather()

const devices = ref<Device[]>([])
const homeDevice = computed(() => devices.value[0] || null)

interface WidgetStatus {
  ts?: number
  ok: boolean
  code: string
  message?: string
}

const widgetStatus = ref<WidgetStatus | null>(null)
const widgetUpdateHistory = ref<number[]>([])
const backgroundPermissionGranted = ref(true)

// Keep the displayed status in sync with the *actual* permission state:
// - A stale "no_permission" status is resolved once background location is granted.
// - If background location was revoked, surface it even when the last stored
//   refresh succeeded (it can't succeed in the background anymore).
const effectiveWidgetStatus = computed<WidgetStatus | null>(() => {
  const s = widgetStatus.value
  // The worker status is authoritative for the last refresh. Do not turn a
  // successful refresh or a GPS timeout into a permission error merely because
  // the separate native background-permission probe is temporarily stale.
  if (!s) {
    return backgroundPermissionGranted.value ? null : {
      ok: false,
      code: 'no_permission',
      message: 'Background location permission is not available.'
    }
  }
  return s
})

const showBackgroundPermissionWarning = computed(() =>
  !backgroundPermissionGranted.value &&
  (!widgetStatus.value || widgetStatus.value.code === 'no_permission')
)

const widgetStatusText = computed(() => {
  const s = effectiveWidgetStatus.value
  if (!s) return ''
  if (s.ok) {
    if (widgetUpdateHistory.value.length) {
      const times = widgetUpdateHistory.value
        .map(t => new Date(t).toLocaleTimeString())
        .join(' · ')
      return `Updated ${times}`
    }
    return s.ts ? `Updated ${new Date(s.ts).toLocaleTimeString()}` : 'Widget is up to date'
  }
  switch (s.code) {
    case 'no_permission':
      return "The widget needs 'Allow all the time' location access to refresh in the background."
    case 'no_gps':
      return s.message || 'The widget could not get a current location fix.'
    case 'no_key':
    case 'no_base_url':
      return 'Log in to the app to enable the widget.'
    case 'http':
      return 'The widget server had an error. It will retry automatically.'
    case 'dns':
      return s.message || 'The widget could not resolve the configured server hostname.'
    case 'network':
      return s.message || 'The widget network request failed.'
    default:
      return s.message || 'The widget could not refresh. It will retry automatically.'
  }
})

const widgetStatusAction = computed<{ label: string, handler: () => void } | null>(() => {
  const s = effectiveWidgetStatus.value
  if (!s || s.ok) return null
  if (s.code === 'no_permission') {
    return { label: 'Open settings', handler: openBackgroundPermissionSettings }
  }
  if (s.code === 'no_gps') {
    return { label: 'Turn on location', handler: openLocationSettings }
  }
  return null
})

let weatherInterval: any = null

watch(isLoggedIn, async (loggedIn) => {
  if (!loggedIn) {
    devices.value = []
    stopWeatherPolling()
    router.push('/public/login')
    return
  }

  await Promise.all([
    initializeHomeWeather(),
    loadDevices()
  ])
  startWeatherPolling()
}, { immediate: true })

onMounted(async () => {
  if (!isLoggedIn.value && !isUserLoading.value) {
    await fetchUserInfo()
  }

  if (!isLoggedIn.value && !isUserLoading.value) {
    router.push('/public/login')
    return
  }

  try {
    App.addListener('appStateChange', ({ isActive }) => {
      if (isActive) {
        startWeatherPolling()
        refreshWeather(false)
        loadWidgetStatus()
      } else {
        stopWeatherPolling()
      }
    })
  } catch {
    // Not on mobile
  }

  // Native MainActivity.onResume() fires this directly; more reliable than
  // appStateChange for detecting a return from the system permission settings.
  window.addEventListener('waqdAppResume', onAppResume)
  // Web/dev fallback: fires when returning to the tab.
  document.addEventListener('visibilitychange', onVisibilityChange)

  await loadWidgetStatus()
})

onUnmounted(() => {
  stopWeatherPolling()
  window.removeEventListener('waqdAppResume', onAppResume)
  document.removeEventListener('visibilitychange', onVisibilityChange)
})

function onAppResume(): void {
  console.log('[WAQD widget] waqdAppResume event received')
  loadWidgetStatus()
}

function onVisibilityChange(): void {
  if (!document.hidden) {
    console.log('[WAQD widget] visibilitychange -> visible')
    loadWidgetStatus()
  }
}

function startWeatherPolling() {
  stopWeatherPolling()
  if (!isLoggedIn.value) return
  // Refresh weather every 30 minutes while app is in foreground
  weatherInterval = setInterval(() => refreshWeather(), 30 * 60 * 1000)
}

function stopWeatherPolling() {
  if (weatherInterval) {
    clearInterval(weatherInterval)
    weatherInterval = null
  }
}

async function initializeHomeWeather(): Promise<void> {
  await loadSavedLocation()
  await loadWeather(false, false)
}

async function loadDevices(): Promise<void> {
  try {
    const response = await fetch('/api/user/devices', {
      credentials: 'include'
    })

    if (!response.ok) {
      throw new Error('Failed to load devices')
    }

    const data = await response.json()
    devices.value = data.devices || []

    devices.value.forEach(device => {
      if (device.weather) {
        setWeatherData(device.device_id, device.weather)
      }
    })
  } catch (error) {
    console.error('Error loading home devices:', error)
    devices.value = []
  }
}

function connectToDevice(device: Device): void {
  router.push(`/rest/device/${device.id}`)
}

function formatLocationLabel(location: WeatherLocationPayload): string {
  return [location.name, location.state || location.county, location.country]
    .filter(Boolean)
    .join(', ')
}

function translateWeatherCondition(weather: { wid?: number, main?: string }): string {
  if (weather.wid !== undefined) {
    const key = `weather_${weather.wid}`
    const translated = t(key)
    if (translated !== key) {
      return translated
    }
  }

  if (weather.main) {
    const key = `weather_${weather.main.toLowerCase()}`
    const translated = t(key)
    if (translated !== key) {
      return translated
    }

    return weather.main
  }

  return ''
}

async function refreshWeather(force = false): Promise<void> {
  await loadWeather(force, false)
}

async function loadWidgetStatus(): Promise<void> {
  try {
    const { value } = await Preferences.get({ key: 'waqd.widget.lastStatus' })
    widgetStatus.value = value ? JSON.parse(value) : null
  } catch {
    widgetStatus.value = null
  }
  try {
    const { value } = await Preferences.get({ key: 'waqd.widget.updateHistory' })
    widgetUpdateHistory.value = value ? JSON.parse(value) : []
  } catch {
    widgetUpdateHistory.value = []
  }
  console.log('[WAQD widget] loadWidgetStatus called, isNative:', Capacitor.isNativePlatform())
  if (Capacitor.isNativePlatform()) {
    try {
      const { granted } = await LocationPermission.isBackgroundGranted()
      console.log('[WAQD widget] isBackgroundGranted result:', granted)
      backgroundPermissionGranted.value = granted
    } catch (err) {
      console.error('[WAQD widget] isBackgroundGranted FAILED:', err)
      backgroundPermissionGranted.value = true
    }
  } else {
    backgroundPermissionGranted.value = true
  }
}

async function openBackgroundPermissionSettings(): Promise<void> {
  if (!Capacitor.isNativePlatform()) return
  try {
    await LocationPermission.openAppDetails()
  } catch {
    try {
      await NativeSettings.openAndroid({ option: AndroidSettings.ApplicationDetails })
    } catch { }
  }
}

async function openLocationSettings(): Promise<void> {
  if (!Capacitor.isNativePlatform()) return
  try {
    await NativeSettings.openAndroid({ option: AndroidSettings.Location })
  } catch { }
}
</script>

<style scoped>
.scroll-container {
  overflow-y: auto;
  overflow-x: hidden;
  height: calc(100vh - 4rem);
  width: 100%;
  max-width: 100vw;
}

@media (min-width: 768px) {
  .scroll-container {
    scroll-snap-type: y mandatory;
  }
}

.snap-section {
  overflow-x: hidden;
  max-width: 100vw;
}

@media (min-width: 768px) {
  .snap-section {
    scroll-snap-align: start;
    scroll-snap-stop: always;
  }
}

.snap-section img {
  max-width: 100%;
  height: auto;
}

.hero-content {
  max-width: 100%;
  box-sizing: border-box;
}

.hero-bg-main {
  background-image: url(/static/gui_base/pascal-debrunner-UjyUlxr1Yjo-unsplash.avif);
  background-size: cover;
  background-position: center;
  background-repeat: no-repeat;
}
</style>