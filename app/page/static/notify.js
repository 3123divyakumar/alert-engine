import { byId } from "./dom.js";

export function notifications() {
  const toggle = byId("notify"), note = byId("notice");
  let sound, enabled = false, permission = false;

  toggle.onclick = async () => {
    toggle.disabled = true;
    note.textContent = "";
    if (!enabled) {
      try {
        sound ??= new AudioContext();
        await sound.resume();
      } catch { sound = null; }
      try {
        permission = "Notification" in window && await Notification.requestPermission() === "granted";
      } catch { permission = false; }
      if (!permission) note.textContent = "Browser notifications are off. Check site permissions.";
      if (!sound) note.textContent += " Sound is unavailable.";
      enabled = permission || !!sound;
    } else {
      enabled = false;
      sound?.suspend();
    }
    toggle.querySelector("span").textContent = enabled ? (permission ? "Notify on" : "Sound on") : "Notify me";
    toggle.setAttribute("aria-pressed", String(enabled));
    toggle.disabled = false;
  };

  return alerts => {
    if (!enabled || !alerts.length) return;
    if (sound) {
      const tone = sound.createOscillator(), gain = sound.createGain();
      const t = sound.currentTime;
      tone.frequency.value = 620;
      gain.gain.setValueAtTime(0, t);
      gain.gain.linearRampToValueAtTime(0.045, t + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.32);
      tone.connect(gain).connect(sound.destination);
      tone.start(t);
      tone.stop(t + 0.33);
    }
    if (permission) {
      const first = alerts[0];
      const title = alerts.length > 1 ? alerts.length + " new alerts" : first.symbol;
      try { new Notification(title, { body: first.symbol + " · " + first.rule_name }); }
      catch { note.textContent = "This browser cannot show notifications here."; }
    }
  };
}
