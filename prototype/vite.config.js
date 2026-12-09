import { defineConfig } from 'vite';
import basicSsl from '@vitejs/plugin-basic-ssl';

// https on the LAN so geolocation works when opened on a phone.
// HTTP=1 (npm run dev:http) serves plain http instead; location then only works on localhost.
const http = process.env.HTTP === '1';

export default defineConfig({
  plugins: http ? [] : [basicSsl()],
  server: { host: true, port: 5180, allowedHosts: ['.ngrok-free.app', '.ngrok.app', '.ngrok.dev', '.ngrok.io'] },
});
