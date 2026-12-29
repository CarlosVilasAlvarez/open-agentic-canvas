/** Animations of the player itself, which pause and change speed together with the boards. */
export class Movement {
  readonly #running = new Set<Animation>();
  #rate = 1;
  #paused = false;

  /** Animates an element and leaves it as the last keyframe says. */
  async run(element: Element, frames: Keyframe[], timing: KeyframeAnimationOptions): Promise<void> {
    const animation = element.animate(frames, { fill: 'forwards', ...timing });
    animation.playbackRate = this.#rate;
    if (this.#paused) {
      animation.pause();
    }
    this.#running.add(animation);
    try {
      await animation.finished;
    } catch (error) {
      // Cancelled: something newer moves the element now.
      if (!(error instanceof DOMException)) throw error;
    } finally {
      this.#running.delete(animation);
    }
  }

  pause(): void {
    this.#paused = true;
    for (const animation of this.#running) {
      animation.pause();
    }
  }

  resume(): void {
    this.#paused = false;
    for (const animation of this.#running) {
      animation.play();
    }
  }

  setRate(rate: number): void {
    this.#rate = rate;
    for (const animation of this.#running) {
      animation.updatePlaybackRate(rate);
    }
  }
}
