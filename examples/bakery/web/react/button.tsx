import type { ButtonHTMLAttributes } from 'react';

type Props = ButtonHTMLAttributes<HTMLButtonElement> & {
  label: string;
  variant?: 'primary' | 'quiet';
};

const variants = { primary: 'bg-accent text-on-accent', quiet: 'text-accent' };

export function Button({ label, variant = 'primary', type = 'button', ...rest }: Props) {
  return (
    <button
      type={type}
      className={`min-h-[52px] cursor-pointer rounded-control px-6 text-strong transition active:scale-98 disabled:cursor-default disabled:opacity-55 ${variants[variant]}`}
      {...rest}
    >
      {label}
    </button>
  );
}
