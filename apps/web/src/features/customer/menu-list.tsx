import { Button } from "@/components/ui/button";
import type { components } from "@/lib/api/schema";

import { baht } from "../pos/order-panel";
import { type Cart } from "./cart";

type Category = components["schemas"]["CustomerMenuCategory"];
type MenuItem = components["schemas"]["CustomerMenuItem"];

export function MenuList({
  categories,
  cart,
  canOrder,
  onAdd,
}: {
  categories: Category[];
  cart: Cart;
  canOrder: boolean;
  onAdd: (item: MenuItem) => void;
}) {
  if (categories.length === 0) {
    return <p className="text-muted-foreground py-6 text-center">ยังไม่มีเมนูที่สั่งได้</p>;
  }
  return (
    <div className="flex flex-col gap-6">
      {categories.map((c) => (
        <section key={c.id} aria-label={c.name} className="flex flex-col gap-2">
          <h2 className="text-lg font-semibold">{c.name}</h2>
          <ul className="flex flex-col gap-2">
            {c.items.map((x) => {
              const inCart = cart.lines[x.id]?.quantity ?? 0;
              return (
                <li key={x.id} className="flex flex-wrap items-center gap-3 rounded-lg border p-2">
                  {x.image_url ? (
                    // eslint-disable-next-line @next/next/no-img-element -- served by the API, already resized
                    <img
                      src={x.image_url}
                      alt=""
                      className="size-16 shrink-0 rounded-md object-cover"
                    />
                  ) : (
                    <div className="bg-muted size-16 shrink-0 rounded-md" aria-hidden />
                  )}
                  <div className="min-w-32 flex-1">
                    <p className="font-medium">{x.name}</p>
                    {x.description && (
                      <p className="text-muted-foreground line-clamp-2 text-sm">{x.description}</p>
                    )}
                    <p className="text-sm">
                      {x.pricing_type === "included" ? (
                        <span className="text-green-700 dark:text-green-400">รวมในแพ็กเกจ</span>
                      ) : (
                        <span>{baht(x.price)} บาท</span>
                      )}
                    </p>
                  </div>
                  <div className="flex flex-col items-center gap-1">
                    <Button
                      size="sm"
                      aria-label={`เพิ่ม ${x.name}`}
                      disabled={!canOrder}
                      onClick={() => onAdd(x)}
                    >
                      เพิ่ม
                    </Button>
                    {inCart > 0 && (
                      <span className="text-xs" aria-label={`${x.name} ในตะกร้า`}>
                        ในตะกร้า {inCart}
                      </span>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        </section>
      ))}
    </div>
  );
}
