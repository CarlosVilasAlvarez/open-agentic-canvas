export type Item = {
  name: string;
  detail: string;
  price: number;
  qty: number;
  shape: 'loaf' | 'croissant';
};

export const initialItems: Item[] = [
  { name: 'Country loaf', detail: '1 kg, 24 h rise', price: 4.8, qty: 1, shape: 'loaf' },
  { name: 'Rye with seeds', detail: '700 g', price: 5.2, qty: 0, shape: 'loaf' },
  { name: 'Butter croissant', detail: 'Baked at 7:00', price: 1.9, qty: 2, shape: 'croissant' },
];

const euros = new Intl.NumberFormat('en-IE', { style: 'currency', currency: 'EUR' });

export const money = (amount: number) => euros.format(amount);
export const totalOf = (items: Item[]) => items.reduce((sum, i) => sum + i.qty * i.price, 0);
export const countOf = (items: Item[]) => items.reduce((sum, i) => sum + i.qty, 0);
