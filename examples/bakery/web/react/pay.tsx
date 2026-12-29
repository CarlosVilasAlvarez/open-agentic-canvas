import { useState, type FormEvent } from 'react';

import { Button } from './button';
import { money, totalOf, type Item } from './items';

export type PayStatus = 'idle' | 'sending' | 'declined';

type Props = {
  items: Item[];
  initialEmail: string;
  initialStatus: PayStatus;
  onBack: () => void;
  onPaid: () => void;
};

/** Stands in for the request to the bank. */
const charge = () => new Promise<void>((resolve) => setTimeout(resolve, 900));

export function Pay({ items, initialEmail, initialStatus, onBack, onPaid }: Props) {
  const [email, setEmail] = useState(initialEmail);
  const [status, setStatus] = useState(initialStatus);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setStatus('sending');
    await charge();
    onPaid();
  };

  return (
    <main className="mx-auto grid max-w-[520px] gap-6 px-4 pt-4 pb-8">
      <button
        type="button"
        data-testid="back"
        onClick={onBack}
        className="inline-flex min-h-[44px] cursor-pointer items-center justify-self-start text-strong text-accent"
      >
        Change the order
      </button>
      <h1 data-testid="title" className="text-title">
        Pay and collect tomorrow
      </h1>
      <ul data-testid="lines" className="grid gap-2 rounded-card bg-paper p-4 tabular-nums">
        {items
          .filter((item) => item.qty > 0)
          .map((item) => (
            <li key={item.name} className="flex justify-between">
              <span>
                {item.qty} × {item.name}
              </span>
              <span>{money(item.qty * item.price)}</span>
            </li>
          ))}
        <li className="flex justify-between border-t border-line pt-3 text-strong">
          <span>Total</span>
          <span data-testid="total">{money(totalOf(items))}</span>
        </li>
      </ul>
      <form data-testid="form" onSubmit={submit} className="grid gap-4">
        <label className="grid gap-1 text-strong">
          Email for the receipt
          <input
            data-testid="email"
            type="email"
            autoComplete="email"
            placeholder="name@example.com"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            className="h-[52px] w-full rounded-control border border-quiet bg-paper px-4 text-body"
          />
        </label>
        {status === 'declined' && (
          <p
            role="alert"
            data-testid="alert"
            className="animate-shake rounded-control bg-bad-soft px-4 py-3 text-bad motion-reduce:animate-none"
          >
            The card was declined. Nothing was charged: try another card.
          </p>
        )}
        {status === 'sending' ? (
          <Busy />
        ) : (
          <Button data-testid="pay" type="submit" label="Pay" disabled={!email.includes('@')} />
        )}
      </form>
    </main>
  );
}

const Busy = () => (
  <p
    role="status"
    data-testid="busy"
    className="flex min-h-[52px] items-center justify-center gap-3 text-quiet"
  >
    <svg
      viewBox="0 0 24 24"
      aria-hidden
      fill="none"
      strokeWidth="3"
      className="size-[22px] animate-[spin_0.8s_linear_infinite]"
    >
      <circle cx="12" cy="12" r="9" className="stroke-line" />
      <path d="M12 3a9 9 0 0 1 9 9" strokeLinecap="round" className="stroke-accent" />
    </svg>
    Paying
  </p>
);
