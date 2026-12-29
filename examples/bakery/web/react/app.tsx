import { useState } from 'react';

import { Breads } from './breads';
import { initialItems, type Item } from './items';
import { Pay, type PayStatus } from './pay';
import { Ready } from './ready';

type Screen = 'breads' | 'pay' | 'ready';

/** The address can open any screen in any state, such as `?screen=pay&status=declined`. */
const address = new URLSearchParams(location.search);
document.documentElement.dataset.theme = address.get('theme') ?? '';

export function App() {
  const [screen, setScreen] = useState((address.get('screen') ?? 'breads') as Screen);
  const [items, setItems] = useState(initialItems);
  const change = (index: number, qty: number) =>
    setItems((all: Item[]) => all.map((item, i) => (i === index ? { ...item, qty } : item)));

  switch (screen) {
    case 'breads':
      return <Breads items={items} onChange={change} onOrder={() => setScreen('pay')} />;
    case 'pay':
      return (
        <Pay
          items={items}
          initialEmail={address.get('email') ?? ''}
          initialStatus={(address.get('status') ?? 'idle') as PayStatus}
          onBack={() => setScreen('breads')}
          onPaid={() => setScreen('ready')}
        />
      );
    case 'ready':
      return <Ready onAgain={() => setScreen('breads')} />;
  }
}
