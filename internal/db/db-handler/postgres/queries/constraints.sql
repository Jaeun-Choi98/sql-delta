-- PK/UNIQUE/CHECK/FK/EXCLUDE 제약
-- 바인드: $1 = 스키마 이름
SELECT c.relname, con.conname, con.contype::text, pg_get_constraintdef(con.oid),
       array_to_json(ARRAY(SELECT a.attname::text
                             FROM unnest(con.conkey) WITH ORDINALITY k(num, ord)
                             JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = k.num
                            ORDER BY k.ord))::text,
       COALESCE(rn.nspname, ''), COALESCE(rc.relname, ''),
       array_to_json(ARRAY(SELECT a.attname::text
                             FROM unnest(con.confkey) WITH ORDINALITY k(num, ord)
                             JOIN pg_attribute a ON a.attrelid = con.confrelid AND a.attnum = k.num
                            ORDER BY k.ord))::text
  FROM pg_constraint con
  JOIN pg_class c ON c.oid = con.conrelid
  JOIN pg_namespace n ON n.oid = c.relnamespace
  LEFT JOIN pg_class rc ON rc.oid = con.confrelid
  LEFT JOIN pg_namespace rn ON rn.oid = rc.relnamespace
 WHERE n.nspname = $1 AND NOT c.relispartition
   AND con.contype IN ('p', 'u', 'c', 'f', 'x') AND con.conparentid = 0
 ORDER BY c.relname, con.conname;
