import { writable } from 'svelte/store';
import { browser } from '$app/environment';

export type FontSize = 'large' | 'small';

export interface Settings {
  fontSize: FontSize;
}

const STORAGE_KEY = '18sh-settings';

const defaultSettings: Settings = {
  fontSize: 'large'
};

function createSettingsStore() {
  // Load from localStorage if in browser
  const initialSettings = browser 
    ? loadSettings() 
    : defaultSettings;

  const { subscribe, set, update } = writable<Settings>(initialSettings);

  return {
    subscribe,
    set: (settings: Settings) => {
      set(settings);
      if (browser) {
        saveSettings(settings);
        applyFontSize(settings.fontSize);
      }
    },
    update: (updater: (s: Settings) => Settings) => {
      update(settings => {
        const newSettings = updater(settings);
        if (browser) {
          saveSettings(newSettings);
          applyFontSize(newSettings.fontSize);
        }
        return newSettings;
      });
    },
    toggleFontSize: () => {
      update(settings => {
        const newFontSize: FontSize = settings.fontSize === 'large' ? 'small' : 'large';
        const newSettings = { ...settings, fontSize: newFontSize };
        if (browser) {
          saveSettings(newSettings);
          applyFontSize(newFontSize);
        }
        return newSettings;
      });
    },
    init: () => {
      if (browser) {
        const settings = loadSettings();
        set(settings);
        applyFontSize(settings.fontSize);
      }
    }
  };
}

function loadSettings(): Settings {
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    if (stored) {
      const parsed = JSON.parse(stored);
      return { ...defaultSettings, ...parsed };
    }
  } catch (e) {
    console.error('Failed to load settings:', e);
  }
  return defaultSettings;
}

function saveSettings(settings: Settings): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(settings));
  } catch (e) {
    console.error('Failed to save settings:', e);
  }
}

function applyFontSize(size: FontSize): void {
  if (!browser) return;
  
  const root = document.documentElement;
  if (size === 'small') {
    root.classList.add('font-size-small');
  } else {
    root.classList.remove('font-size-small');
  }
}

export const settings = createSettingsStore();
