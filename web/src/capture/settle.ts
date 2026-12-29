// Brings a page to rest, so that two pictures of it are the same picture.

interface Runtime {
  __oac?: { settle(): void };
}

function finish(animation: Animation): void {
  try {
    animation.finish();
  } catch {
    // An endless animation has no end: it rests at its start.
    animation.pause();
    animation.currentTime = 0;
  }
}

export async function settle(): Promise<void> {
  await document.fonts.ready;
  await Promise.all(
    [...document.images].map((image) => {
      image.loading = 'eager';
      return image.decode().catch(() => undefined);
    }),
  );
  const board = (window as Runtime).__oac;
  board?.settle();
  document.getAnimations().forEach(finish);
  for (const drawing of document.querySelectorAll('svg')) {
    drawing.pauseAnimations();
  }
  // A board holds the clock, so its frames only come when asked for.
  if (board === undefined) {
    await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  }
}
