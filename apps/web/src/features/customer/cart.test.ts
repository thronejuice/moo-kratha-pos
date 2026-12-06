import { beforeEach, describe, expect, it } from "vitest";

import {
  addToCart,
  cartCount,
  cartExtra,
  cartSignature,
  emptyCart,
  loadCart,
  saveCart,
  setQuantity,
} from "./cart";

const beer = { id: "b", name: "เบียร์", price: 65, included: false };
const pork = { id: "p", name: "หมูสไลซ์", price: 0, included: true };

describe("cart", () => {
  beforeEach(() => localStorage.clear());

  it("adds, caps at the limit, and removes at zero", () => {
    let c = emptyCart("s1");
    c = addToCart(c, beer, 2);
    c = addToCart(c, beer, 2);
    c = addToCart(c, beer, 2);
    expect(c.lines.b.quantity).toBe(2);
    c = setQuantity(c, "b", 99, 2);
    expect(c.lines.b.quantity).toBe(2);
    c = setQuantity(c, "b", 0, 2);
    expect(cartCount(c)).toBe(0);
    expect(setQuantity(c, "missing", 1, 2)).toBe(c);
  });

  it("charges only for extra items", () => {
    let c = emptyCart("s1");
    c = addToCart(c, pork, 10);
    c = addToCart(c, beer, 10);
    c = addToCart(c, beer, 10);
    expect(cartCount(c)).toBe(3);
    expect(cartExtra(c)).toBe(130);
  });

  it("signs a basket independent of the order lines were added in", () => {
    const a = addToCart(addToCart(emptyCart("s"), beer, 9), pork, 9);
    const b = addToCart(addToCart(emptyCart("s"), pork, 9), beer, 9);
    expect(cartSignature(a, " ")).toBe(cartSignature(b, ""));
    expect(cartSignature(a, "")).not.toBe(cartSignature(addToCart(a, beer, 9), ""));
    expect(cartSignature(a, "เผ็ด")).not.toBe(cartSignature(a, ""));
  });

  it("keeps the basket across reloads for the same session only", () => {
    const c = addToCart(emptyCart("s1"), beer, 10);
    saveCart("qr", c);
    expect(loadCart("qr", "s1").lines.b.quantity).toBe(1);
    expect(cartCount(loadCart("qr", "s2"))).toBe(0);
    expect(cartCount(loadCart("other", "s1"))).toBe(0);
    saveCart("qr", emptyCart("s1"));
    expect(localStorage.getItem("mkp-cart:qr")).toBeNull();
  });

  it("survives corrupt storage", () => {
    localStorage.setItem("mkp-cart:qr", "{nope");
    expect(cartCount(loadCart("qr", "s1"))).toBe(0);
  });
});
