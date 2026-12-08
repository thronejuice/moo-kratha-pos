type ApiErrorBody = { error?: { code?: string } };

const MESSAGES: Record<string, string> = {
  QR_NOT_FOUND: "QR code นี้ใช้งานไม่ได้ กรุณาแจ้งพนักงาน",
  NO_ACTIVE_SESSION: "โต๊ะนี้ยังไม่เปิดให้บริการ กรุณาแจ้งพนักงาน",
  SESSION_NOT_ACTIVE: "ตอนนี้สั่งอาหารไม่ได้ กรุณาแจ้งพนักงาน",
  SESSION_EXPIRED: "หมดเวลารับประทานแล้ว กรุณาแจ้งพนักงานหากต้องการสั่งเพิ่ม",
  SESSION_ENDED: "โต๊ะนี้ปิดแล้ว ขอบคุณที่ใช้บริการ",
  QUANTITY_LIMIT: "สั่งรายการเดียวกันได้ไม่เกินจำนวนที่ร้านกำหนดต่อครั้ง",
  TOO_MANY_PENDING: "มีรายการรอทำอยู่มากแล้ว กรุณารอให้ครัวทำบางส่วนเสร็จก่อน",
  CANCEL_NOT_ALLOWED: "ยกเลิกรายการนี้เองไม่ได้แล้ว กรุณาแจ้งพนักงาน",
  ITEM_NOT_IN_PACKAGE: "เมนูนี้ไม่อยู่ในแพ็กเกจของโต๊ะคุณ",
  INVALID_ITEM: "เมนูบางรายการหมดหรือถูกปิดขายแล้ว กรุณาตรวจตะกร้า",
  IDEMPOTENCY_KEY_REUSED: "ส่งออเดอร์ไม่สำเร็จ กรุณาลองกดส่งอีกครั้ง",
  RATE_LIMITED: "ลองบ่อยเกินไป กรุณารอสักครู่",
  VALIDATION_ERROR: "ข้อมูลไม่ถูกต้อง กรุณาตรวจสอบอีกครั้ง",
};

export function customerErrorCode(error: unknown): string | undefined {
  return (error as ApiErrorBody | undefined)?.error?.code;
}

/** Thai message for a guest-facing API error. */
export function customerError(error: unknown): string {
  const code = customerErrorCode(error);
  return (code && MESSAGES[code]) || "เกิดข้อผิดพลาด กรุณาลองใหม่อีกครั้ง";
}

export const ITEM_STATUS_LABELS = {
  pending: "รอทำ",
  preparing: "กำลังทำ",
  ready: "พร้อมเสิร์ฟ",
  served: "เสิร์ฟแล้ว",
  cancelled: "ยกเลิก",
} as const;
