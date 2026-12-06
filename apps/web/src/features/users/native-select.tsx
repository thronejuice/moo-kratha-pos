import { cn } from "@/lib/utils";

/** A plain <select> styled like the other inputs: accessible and trivially testable. */
export function NativeSelect({ className, ...props }: React.ComponentProps<"select">) {
  return (
    <select
      className={cn(
        "border-input focus-visible:ring-ring h-9 w-full rounded-md border bg-transparent px-3 text-sm outline-none focus-visible:ring-2 disabled:opacity-50",
        className,
      )}
      {...props}
    />
  );
}
