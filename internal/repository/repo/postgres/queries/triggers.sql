-- 트리거 (파티션 자식에 복제된 트리거 제외)
-- 바인드: $1 = 스키마 이름
SELECT t.tgname, c.relname, pg_get_triggerdef(t.oid, true)
  FROM pg_trigger t
  JOIN pg_class c ON c.oid = t.tgrelid
  JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1 AND NOT t.tgisinternal AND NOT c.relispartition
 ORDER BY c.relname, t.tgname;
