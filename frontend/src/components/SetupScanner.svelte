<script lang="ts">
  import { i18n } from '$lib/i18n';
  import { decodeQR } from 'qr/decode.js';
  import AppDialog from '$components/ui/AppDialog.svelte';
  import { parseScannedSetupLink } from '$lib/setup-scan';
  import { relayStore } from '$lib/store';

  let { open = $bindable(false) }: { open?: boolean } = $props();
  let video = $state<HTMLVideoElement>();
  let ready = $state(false);
  let cameraError = $state('');
  let refusal = $state('');
  const startError = () => $i18n('scan.camera_start_failed');

  function cameraErrorMessage(error: unknown): string {
    switch (error && typeof error === 'object' && 'name' in error ? error.name : '') {
      case 'NotAllowedError':
      case 'SecurityError':
        return $i18n('scan.camera_denied');
      case 'NotFoundError':
      case 'OverconstrainedError':
        return $i18n('scan.no_camera');
      default:
        return startError();
    }
  }

  $effect(() => {
    if (!open || !video) return;
    const preview = video;
    let stopped = false;
    let tracks: MediaStreamTrack[] = [];
    let timer: ReturnType<typeof setTimeout> | undefined;
    let lastText: string | undefined;

    function stop() {
      stopped = true;
      clearTimeout(timer);
      for (const track of tracks) {
        track.removeEventListener('ended', trackEnded);
        track.stop();
      }
      tracks = [];
      preview.srcObject = null;
    }

    function trackEnded() {
      cameraError = startError();
      stop();
    }

    function close() {
      stop();
      open = false;
    }

    function visibilityChanged() {
      if (document.visibilityState === 'hidden') close();
    }

    function readFrame(context: CanvasRenderingContext2D): string | undefined {
      const { videoWidth, videoHeight, readyState } = preview;
      const side = Math.min(videoWidth, videoHeight);
      if (readyState < HTMLMediaElement.HAVE_CURRENT_DATA || !side) return;
      const size = Math.min(side, 720);
      const canvas = context.canvas;
      if (canvas.width !== size || canvas.height !== size) canvas.width = canvas.height = size;
      try {
        context.drawImage(preview, (videoWidth - side) / 2, (videoHeight - side) / 2, side, side, 0, 0, size, size);
        return decodeQR(context.getImageData(0, 0, size, size));
      } catch {
        return;
      }
    }

    function scan(context: CanvasRenderingContext2D) {
      const text = readFrame(context);
      if (text !== undefined && text !== lastText) {
        lastText = text;
        const link = parseScannedSetupLink(text, location.protocol, Date.now());
        const result = typeof link === 'string' ? link : relayStore.importSetupLink(link, true, false);
        if (result === true) {
          close();
          return;
        }
        refusal = result === 'not-setup' ? $i18n('scan.not_setup')
          : result === 'expired' ? $i18n('scan.expired')
            : $i18n('scan.code_invalid');
      }
      timer = setTimeout(() => scan(context), 200);
    }

    async function start() {
      if (!navigator.mediaDevices?.getUserMedia) {
        cameraError = $i18n('scan.camera_unavailable');
        return;
      }
      try {
        const stream = await navigator.mediaDevices.getUserMedia({
          audio: false,
          video: { facingMode: { ideal: 'environment' }, width: { ideal: 1280 }, height: { ideal: 720 } },
        });
        tracks = stream.getTracks();
        if (stopped) {
          stop();
          return;
        }
        if (tracks.some(track => track.readyState === 'ended')) {
          trackEnded();
          return;
        }
        for (const track of tracks) track.addEventListener('ended', trackEnded);
        preview.srcObject = stream;
        await preview.play();
        if (stopped) return;
        const context = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
        if (!context) throw new Error();
        ready = true;
        timer = setTimeout(() => scan(context), 200);
      } catch (error) {
        if (stopped) return;
        cameraError = cameraErrorMessage(error);
        stop();
      }
    }

    if (document.visibilityState === 'hidden') {
      close();
      return;
    }
    document.addEventListener('visibilitychange', visibilityChanged);
    window.addEventListener('pagehide', close);
    void start();
    return () => {
      document.removeEventListener('visibilitychange', visibilityChanged);
      window.removeEventListener('pagehide', close);
      stop();
    };
  });
</script>

<AppDialog id="setup-scanner" bind:open title={$i18n('scan.setup_code')} description={$i18n('scan.setup_desc')}>
  <video bind:this={video} hidden={Boolean(cameraError)} playsinline muted autoplay aria-label={$i18n('scan.camera_preview')} style="width:100%;aspect-ratio:1;object-fit:cover;background:black"></video>
  <p class="hint" role="status">
    {#if !cameraError}{ready ? 'Point the camera at the QR code shown on your computer.' : 'Starting camera…'}{/if}
  </p>
  <p class="error" role="alert">
    {#if cameraError}{cameraError}<br />You can still open the setup link, or add the relay in Settings.{:else}{refusal}{/if}
  </p>
  <button type="button" class="button button-secondary" onclick={() => { open = false; }}>{$i18n('common.cancel')}</button>
</AppDialog>
