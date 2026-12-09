type ApiErrorBody = {
  error?: { code?: string; message?: string; details?: Record<string, string> };
};

const MESSAGES: Record<string, string> = {
  INVALID_CREDENTIALS: "ชื่อผู้ใช้หรือรหัสผ่านไม่ถูกต้อง",
  RATE_LIMITED: "ลองบ่อยเกินไป กรุณารอสักครู่แล้วลองใหม่",
  ACCOUNT_LOCKED: "บัญชีถูกล็อกชั่วคราวเพราะกรอกรหัสผ่านผิดหลายครั้ง กรุณาลองใหม่ภายหลัง",
  USERNAME_TAKEN: "ชื่อผู้ใช้นี้ถูกใช้แล้ว",
  WEAK_PASSWORD: "รหัสผ่านต้องยาว 10–128 ตัวอักษร",
  FORBIDDEN: "คุณไม่มีสิทธิ์ทำรายการนี้",
  FORBIDDEN_ROLE: "คุณไม่สามารถจัดการผู้ใช้ที่มีบทบาทสูงกว่าคุณได้",
  CANNOT_MODIFY_SELF: "ไม่สามารถเปลี่ยนบทบาท สถานะ หรือรหัสผ่านของตัวเองในหน้านี้ได้",
  LAST_OWNER: "ต้องมีเจ้าของร้านที่ใช้งานอยู่อย่างน้อยหนึ่งคน",
  USER_NOT_FOUND: "ไม่พบผู้ใช้",
  ZONE_NOT_FOUND: "ไม่พบโซน",
  ZONE_NAME_TAKEN: "มีโซนชื่อนี้อยู่แล้ว",
  ZONE_NOT_EMPTY: "โซนนี้ยังมีโต๊ะอยู่ ให้ย้ายหรือลบโต๊ะก่อน หรือปิดใช้งานโซนแทน",
  TABLE_NOT_FOUND: "ไม่พบโต๊ะ",
  TABLE_CODE_TAKEN: "มีโต๊ะรหัสนี้อยู่แล้ว",
  TABLE_IN_USE: "โต๊ะนี้เคยถูกใช้งานแล้ว ลบไม่ได้ ให้ปิดใช้งานแทน",
  INVALID_ZONE: "ไม่พบโซนที่เลือก",
  SETTINGS_NOT_FOUND: "ไม่พบข้อมูลร้านหรือสาขา",
  CATEGORY_NOT_FOUND: "ไม่พบหมวดหมู่",
  CATEGORY_NAME_TAKEN: "มีหมวดหมู่ชื่อนี้อยู่แล้ว",
  CATEGORY_NOT_EMPTY: "หมวดหมู่นี้ยังมีเมนูอยู่ ให้ย้ายหรือลบเมนูก่อน หรือปิดใช้งานหมวดหมู่แทน",
  INVALID_CATEGORY: "ไม่พบหมวดหมู่ที่เลือก",
  ITEM_NOT_FOUND: "ไม่พบเมนู",
  ITEM_NAME_TAKEN: "มีเมนูชื่อนี้ในหมวดหมู่นี้แล้ว",
  ITEM_IN_USE: "เมนูนี้เคยถูกใช้งานแล้ว ลบไม่ได้ ให้ปิดใช้งานแทน",
  IMAGE_TOO_LARGE: "รูปต้องมีขนาดไม่เกิน 2 MB",
  IMAGE_UNSUPPORTED: "รองรับเฉพาะไฟล์ JPEG, PNG และ WebP",
  IMAGE_CORRUPT: "อ่านไฟล์รูปไม่ได้ กรุณาเลือกไฟล์อื่น",
  PACKAGE_NOT_FOUND: "ไม่พบแพ็กเกจ",
  PACKAGE_NAME_TAKEN: "มีแพ็กเกจชื่อนี้อยู่แล้ว",
  PACKAGE_IN_USE: "แพ็กเกจนี้เคยถูกใช้งานแล้ว ลบไม่ได้ ให้ปิดใช้งานแทน",
  PACKAGE_INACTIVE: "แพ็กเกจนี้ปิดใช้งานอยู่",
  GUEST_TYPE_NOT_FOUND: "ไม่พบประเภทลูกค้า",
  GUEST_TYPE_NAME_TAKEN: "มีประเภทลูกค้าชื่อนี้อยู่แล้ว",
  GUEST_TYPE_IN_USE: "ประเภทลูกค้านี้เคยถูกใช้งานแล้ว ลบไม่ได้ ให้ปิดใช้งานแทน",
  INVALID_GUEST_TYPE: "ประเภทลูกค้าที่เลือกใช้ไม่ได้",
  HEIGHT_RANGE_OVERLAP: "ช่วงความสูงทับซ้อนกับประเภทลูกค้าอื่นที่เปิดใช้งานอยู่",
  INVALID_ITEM: "รายการเมนูที่เลือกใช้ไม่ได้ (ต้องเป็นเมนูตามประเภทที่กำหนดและยังเปิดขายอยู่)",
  SESSION_NOT_FOUND: "ไม่พบ session ของโต๊ะนี้",
  SESSION_NOT_OPEN: "session นี้ปิดไปแล้ว",
  SESSION_NOT_ACTIVE: "ต่อเวลาได้เฉพาะ session ที่กำลังใช้งานอยู่",
  TABLE_OCCUPIED: "โต๊ะนี้มีลูกค้าอยู่แล้ว",
  TABLE_DISABLED: "โต๊ะนี้ถูกปิดใช้งาน",
  TABLE_CLEANING: "โต๊ะนี้กำลังรอทำความสะอาด",
  TABLE_NOT_CLEANING: "โต๊ะนี้ไม่ได้อยู่ในสถานะรอทำความสะอาด",
  INVALID_PACKAGE: "แพ็กเกจที่เลือกใช้ไม่ได้",
  ORDER_ITEM_NOT_FOUND: "ไม่พบรายการอาหารนี้",
  SESSION_EXPIRED: "หมดเวลารับประทานแล้ว ต้องให้ผู้จัดการอนุมัติจึงจะสั่งเพิ่มได้",
  SESSION_HAS_ORDERS: "โต๊ะนี้มีออเดอร์อยู่ ยกเลิกรายการอาหารก่อน หรือใช้ย้ายโต๊ะแทน",
  ITEM_NOT_IN_PACKAGE: "เมนูนี้ไม่อยู่ในแพ็กเกจของโต๊ะนี้",
  INVALID_TRANSITION: "เปลี่ยนสถานะรายการนี้ตามลำดับไม่ได้",
  ITEM_ALREADY_CANCELLED: "รายการนี้ถูกยกเลิกไปแล้ว",
  SESSION_HAS_PAYMENTS: "มีการชำระเงินแล้ว ต้องยกเลิกการชำระก่อนจึงจะแก้ไขได้",
  SESSION_NOT_PENDING_PAYMENT: "ต้องกดเรียกเก็บเงินก่อนจึงจะรับชำระได้",
  ALREADY_PAID: "ชำระครบแล้ว",
  PARTIAL_PAYMENT_NOT_SUPPORTED: "ต้องชำระเต็มจำนวนในครั้งเดียว",
  INSUFFICIENT_CASH: "เงินที่รับมาน้อยกว่ายอดที่ต้องชำระ",
  DISCOUNT_TOO_LARGE: "ส่วนลดมากกว่ายอดบิล",
  DISCOUNT_NOT_FOUND: "บิลนี้ไม่มีส่วนลด",
  PAYMENT_NOT_FOUND: "ไม่พบรายการชำระเงิน",
  PAYMENT_ALREADY_VOIDED: "รายการชำระนี้ถูกยกเลิกไปแล้ว",
  BALANCE_DUE: "ยังชำระไม่ครบ ปิดโต๊ะไม่ได้",
  SESSION_NOT_CLOSED: "ใบเสร็จจะออกได้หลังปิดโต๊ะแล้ว",
  VALIDATION_ERROR: "ข้อมูลไม่ถูกต้อง กรุณาตรวจสอบอีกครั้ง",
};

/** Turn an API error response (or a thrown error) into a Thai message for the user. */
export function errorMessage(error: unknown): string {
  const body = error as ApiErrorBody | undefined;
  const code = body?.error?.code;
  if (code && MESSAGES[code]) return MESSAGES[code];
  return "เกิดข้อผิดพลาด กรุณาลองใหม่อีกครั้ง";
}

export const ROLE_LABELS: Record<string, string> = {
  owner: "เจ้าของร้าน",
  admin: "ผู้ดูแลระบบ",
  manager: "ผู้จัดการ",
  cashier: "แคชเชียร์",
  staff: "พนักงาน",
  kitchen: "ครัว",
};
