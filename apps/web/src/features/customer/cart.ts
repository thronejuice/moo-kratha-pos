export type CartLine = {
  id: string;
  name: string;
  price: number;
  included: boolean;
  quantity: number;
};

/** The basket of one device. Lines are keyed by menu item id. */
export type Cart = { sessionId: string; lines: Record<string, CartLine> };

export const emptyCart = (sessionId: string): Cart => ({ sessionId, lines: {} });

export function addToCart(
  cart: Cart,
  item: { id: string; name: string; price: number; included: boolean },
  max: number,
): Cart {
  const cur = cart.lines[item.id];
  const quantity = Math.min(max, (cur?.quantity ?? 0) + 1);
  return { ...cart, lines: { ...cart.lines, [item.id]: { ...item, quantity } } };
}

/** Set a quantity; 0 (or less) removes the line. */
export function setQuantity(cart: Cart, id: string, quantity: number, max: number): Cart {
  const cur = cart.lines[id];
  if (!cur) return cart;
  const lines = { ...cart.lines };
  if (quantity <= 0) delete lines[id];
  else lines[id] = { ...cur, quantity: Math.min(max, quantity) };
  return { ...cart, lines };
}

export const cartLines = (cart: Cart): CartLine[] => Object.values(cart.lines);

export const cartCount = (cart: Cart): number =>
  cartLines(cart).reduce((n, l) => n + l.quantity, 0);

/** What the basket adds to the bill: only extra items cost money. */
export const cartExtra = (cart: Cart): number =>
  cartLines(cart).reduce((sum, l) => sum + (l.included ? 0 : l.price * l.quantity), 0);

/** Stable text for a basket, so a retry can tell "same basket" from "changed basket". */
export function cartSignature(cart: Cart, note: string): string {
  const lines = cartLines(cart)
    .map((l) => `${l.id}x${l.quantity}`)
    .sort()
    .join(",");
  return `${lines}|${note.trim()}`;
}

const storageKey = (qrToken: string) => `mkp-cart:${qrToken}`;

/** Load this device's basket. A basket from an earlier party at the same table is discarded. */
export function loadCart(qrToken: string, sessionId: string): Cart {
  try {
    const raw = localStorage.getItem(storageKey(qrToken));
    if (raw) {
      const cart = JSON.parse(raw) as Cart;
      if (cart.sessionId === sessionId && cart.lines && typeof cart.lines === "object") return cart;
    }
  } catch {
    // unreadable storage: start with an empty basket
  }
  return emptyCart(sessionId);
}

export function saveCart(qrToken: string, cart: Cart) {
  try {
    if (cartCount(cart) === 0) localStorage.removeItem(storageKey(qrToken));
    else localStorage.setItem(storageKey(qrToken), JSON.stringify(cart));
  } catch {
    // private mode or full storage: the basket just won't survive a reload
  }
}
