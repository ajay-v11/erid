// Location + current weather (Open-Meteo, no key). Falls back to a timezone guess.
const TZ_COORDS = {
  'Asia/Kolkata': [20.6, 79.0], 'Asia/Calcutta': [20.6, 79.0], 'Europe/London': [51.5, -0.1],
  'America/New_York': [40.7, -74.0], 'America/Los_Angeles': [34.1, -118.2], 'Asia/Singapore': [1.35, 103.8],
  'Asia/Dubai': [25.2, 55.3], 'Europe/Berlin': [52.5, 13.4], 'Asia/Tokyo': [35.7, 139.7], 'Australia/Sydney': [-33.9, 151.2],
};

export function guessLocation() {
  const saved = localStorage.getItem('loc');
  if (saved) return JSON.parse(saved);
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
  if (TZ_COORDS[tz]) return { lat: TZ_COORDS[tz][0], lon: TZ_COORDS[tz][1], source: 'timezone' };
  return { lat: 0, lon: -new Date().getTimezoneOffset() / 4, source: 'offset' };
}

export function requestLocation() {
  return new Promise((res) => {
    if (!navigator.geolocation) return res(null);
    navigator.geolocation.getCurrentPosition(
      (p) => {
        const loc = { lat: +p.coords.latitude.toFixed(2), lon: +p.coords.longitude.toFixed(2), source: 'gps' };
        localStorage.setItem('loc', JSON.stringify(loc));
        res(loc);
      },
      () => res(null),
      { maximumAge: 6 * 3600e3, timeout: 8000 },
    );
  });
}

// WMO weather codes -> our sky kinds
function kindFrom(code, cover, precip) {
  if (precip > 0.05 || [51, 53, 55, 61, 63, 65, 80, 81, 82, 95, 96, 99].includes(code)) return 'rain';
  if (cover >= 85 || [45, 48].includes(code)) return 'overcast';
  if (cover >= 35) return 'cloudy';
  return 'clear';
}

export async function fetchWeather(lat, lon) {
  const url = `https://api.open-meteo.com/v1/forecast?latitude=${lat}&longitude=${lon}&current=temperature_2m,cloud_cover,precipitation,weather_code&timezone=auto`;
  const r = await fetch(url);
  if (!r.ok) throw new Error('weather ' + r.status);
  const j = await r.json();
  const c = j.current;
  return { temp: c.temperature_2m, cover: c.cloud_cover / 100, kind: kindFrom(c.weather_code, c.cloud_cover, c.precipitation), code: c.weather_code };
}
