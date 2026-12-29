import { Button } from './button';
import { countOf, money, totalOf, type Item } from './items';

type Props = { items: Item[]; onChange: (index: number, qty: number) => void; onOrder: () => void };

export function Breads({ items, onChange, onOrder }: Props) {
  const count = countOf(items);
  return (
    <>
      <main className="mx-auto grid min-h-screen max-w-[1080px] content-start gap-6 px-4 pt-8 pb-[112px] min-[700px]:pt-12">
        <header className="grid gap-2">
          <h1 data-testid="title" className="text-display">
            Bread for tomorrow
          </h1>
          <p data-testid="deadline" className="text-quiet">
            Order before 22:00 and collect it from 8:00.
          </p>
        </header>
        <ul data-testid="breads" className="grid gap-3 min-[700px]:grid-cols-3">
          {items.map((item, i) => (
            <Bread key={item.name} item={item} index={i} onChange={(qty) => onChange(i, qty)} />
          ))}
        </ul>
      </main>
      <footer
        data-testid="basket"
        className="fixed inset-x-0 bottom-0 flex items-center justify-between gap-4 border-t border-line bg-paper px-4 pt-3 pb-4 min-[700px]:px-[max(16px,calc(50vw-540px+16px))]"
      >
        <p data-testid="total" className="text-strong tabular-nums">
          {count} {count === 1 ? 'item' : 'items'} · {money(totalOf(items))}
        </p>
        <Button data-testid="order" label="Order" disabled={count === 0} onClick={onOrder} />
      </footer>
    </>
  );
}

type BreadProps = { item: Item; index: number; onChange: (qty: number) => void };

function Bread({ item, index, onChange }: BreadProps) {
  return (
    <li
      style={{ animationDelay: `${index * 70}ms` }}
      className="grid animate-arrive grid-cols-[56px_1fr_auto] items-center gap-3 rounded-card bg-paper p-3 motion-reduce:animate-none min-[700px]:grid-cols-1 min-[700px]:justify-items-start min-[700px]:p-6"
    >
      <svg viewBox="0 0 56 56" aria-hidden className="size-[56px] min-[700px]:size-[96px]">
        <rect width="56" height="56" rx="12" className="fill-ground" />
        {item.shape === 'croissant' ? <Croissant /> : <Loaf />}
      </svg>
      <div>
        <h2 className="text-strong">{item.name}</h2>
        <small className="block text-small text-quiet">{item.detail}</small>
        <small className="block text-small text-quiet">{money(item.price)}</small>
      </div>
      <Stepper name={item.name} value={item.qty} onChange={onChange} />
    </li>
  );
}

const Croissant = () => (
  <path d="M9 36c4-15 34-15 38 0-7-4-11-3-13-1-4-3-8-3-12 0-2-2-6-3-13 1z" className="fill-crust" />
);

const Loaf = () => (
  <>
    <ellipse cx="28" cy="30" rx="19" ry="12" className="fill-crust" />
    <path
      d="M18 27l6 6M26 25l6 7M34 25l5 5"
      strokeWidth="2.5"
      strokeLinecap="round"
      className="stroke-paper"
    />
  </>
);

type StepperProps = { name: string; value: number; onChange: (value: number) => void };

const step =
  'size-[44px] cursor-pointer rounded-control border border-line bg-paper text-strong disabled:cursor-default disabled:text-quiet';

function Stepper({ name, value, onChange }: StepperProps) {
  return (
    <div
      role="group"
      aria-label={name}
      className="inline-grid grid-cols-[44px_28px_44px] items-center text-center"
    >
      <button
        type="button"
        aria-label={`One less ${name}`}
        disabled={value === 0}
        onClick={() => onChange(value - 1)}
        className={step}
      >
        −
      </button>
      <output className="text-strong tabular-nums">{value}</output>
      <button
        type="button"
        aria-label={`One more ${name}`}
        onClick={() => onChange(value + 1)}
        className={step}
      >
        +
      </button>
    </div>
  );
}
