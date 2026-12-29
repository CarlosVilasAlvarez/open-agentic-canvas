export const Ready = ({ onAgain }: { onAgain: () => void }) => (
  <main className="grid min-h-screen place-content-center justify-items-center gap-4 bg-accent p-6 text-center text-on-accent">
    <svg
      viewBox="0 0 96 96"
      aria-hidden
      data-testid="tick"
      className="size-[96px] fill-none stroke-current"
    >
      <circle cx="48" cy="48" r="44" strokeWidth="4" opacity="0.35" />
      <path
        d="M30 50l13 13 25-29"
        strokeWidth="6"
        strokeLinecap="round"
        strokeLinejoin="round"
        strokeDasharray="60"
        className="animate-draw motion-reduce:animate-none"
      />
    </svg>
    <h1 data-testid="title" className="text-title">
      Your bread is in tomorrow's batch
    </h1>
    <p data-testid="how" className="max-w-[30ch]">
      Say this at the counter, from 8:00 to 14:00.
    </p>
    <strong data-testid="code" className="text-display tracking-[0.08em]">
      B47
    </strong>
    <button
      type="button"
      data-testid="again"
      onClick={onAgain}
      className="inline-flex min-h-[44px] cursor-pointer items-center text-strong underline"
    >
      Back to the breads
    </button>
  </main>
);
