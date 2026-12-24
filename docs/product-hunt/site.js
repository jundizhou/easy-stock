const video = document.querySelector('video');
const videoStatus = document.querySelector('#video-status');
let pendingTime = null;

function seekVideo(time) {
  if (!video) return;
  if (video.readyState >= 2) {
    video.currentTime = time;
    pendingTime = null;
    playVideo();
  } else {
    pendingTime = time;
    video.preload = 'auto';
    video.load();
  }
  video.focus({ preventScroll: true });
  video.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'center' });
}

function playVideo() {
  video.play().catch(() => {
    if (videoStatus) videoStatus.textContent = 'Chapter selected. Press play to watch the walkthrough.';
  });
}

video?.addEventListener('canplay', () => {
  if (pendingTime !== null) {
    video.currentTime = pendingTime;
    pendingTime = null;
    playVideo();
  }
});
document.querySelectorAll('[data-video-time]').forEach(button => {
  button.addEventListener('click', () => seekVideo(Number(button.dataset.videoTime)));
});

function revealSource() {
  if (!location.hash.startsWith('#source-')) return;
  const source = document.getElementById(location.hash.slice(1));
  if (source instanceof HTMLDetailsElement) source.open = true;
}
revealSource();
window.addEventListener('hashchange', revealSource);
document.querySelectorAll('a[href^="#source-"]').forEach(link => {
  link.addEventListener('click', () => {
    const source = document.getElementById(link.hash.slice(1));
    if (source instanceof HTMLDetailsElement) source.open = true;
  });
});
