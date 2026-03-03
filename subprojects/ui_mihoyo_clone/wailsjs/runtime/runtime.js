/*
 Hybrid runtime adapter for Wails + browser standalone fallback.
*/

const localEvents = new Map();

function hasRuntime() {
  return typeof window !== 'undefined' && !!window.runtime;
}

function ensureEventBucket(name) {
  if (!localEvents.has(name)) {
    localEvents.set(name, []);
  }
  return localEvents.get(name);
}

function localOn(name, callback, maxCallbacks = -1) {
  const bucket = ensureEventBucket(name);
  bucket.push({ callback, maxCallbacks, count: 0 });
  return () => EventsOff(name, callback);
}

function localEmit(name, ...args) {
  const bucket = localEvents.get(name);
  if (!bucket || bucket.length === 0) {
    return;
  }
  const survivors = [];
  for (const entry of bucket) {
    entry.count += 1;
    try {
      entry.callback(...args);
    } catch (err) {
      console.error('[ui_mihoyo_clone] local event callback failed', name, err);
    }
    if (entry.maxCallbacks < 0 || entry.count < entry.maxCallbacks) {
      survivors.push(entry);
    }
  }
  localEvents.set(name, survivors);
}

export function EventsOnMultiple(eventName, callback, maxCallbacks) {
  if (hasRuntime()) {
    return window.runtime.EventsOnMultiple(eventName, callback, maxCallbacks);
  }
  return localOn(eventName, callback, maxCallbacks);
}

export function EventsOn(eventName, callback) {
  return EventsOnMultiple(eventName, callback, -1);
}

export function EventsOnce(eventName, callback) {
  return EventsOnMultiple(eventName, callback, 1);
}

export function EventsOff(eventName, ...additionalEventNames) {
  if (hasRuntime()) {
    return window.runtime.EventsOff(eventName, ...additionalEventNames);
  }
  const names = [eventName, ...additionalEventNames].filter(Boolean);
  for (const name of names) {
    localEvents.delete(name);
  }
}

export function EventsOffAll() {
  if (hasRuntime()) {
    return window.runtime.EventsOffAll();
  }
  localEvents.clear();
}

export function EventsEmit(eventName, ...args) {
  if (hasRuntime()) {
    return window.runtime.EventsEmit(eventName, ...args);
  }
  return localEmit(eventName, ...args);
}

export function ClipboardSetText(text) {
  if (hasRuntime()) {
    return window.runtime.ClipboardSetText(text);
  }
  return navigator.clipboard?.writeText?.(text);
}

export function ClipboardGetText() {
  if (hasRuntime()) {
    return window.runtime.ClipboardGetText();
  }
  return Promise.resolve('');
}
