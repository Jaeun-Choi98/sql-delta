-- 사용자 정의 타입 (ENUM, DOMAIN, 복합 타입)
-- 바인드: $1 = 스키마 이름
SELECT t.typtype::text, t.typname,
       CASE t.typtype
         WHEN 'd' THEN format_type(t.typbasetype, t.typtypmod)
              || COALESCE(' DEFAULT ' || t.typdefault, '')
              || CASE WHEN t.typnotnull THEN ' NOT NULL' ELSE '' END
              || COALESCE((SELECT string_agg(' CONSTRAINT ' || quote_ident(con.conname) || ' '
                                             || pg_get_constraintdef(con.oid), '' ORDER BY con.conname)
                             FROM pg_constraint con WHERE con.contypid = t.oid AND con.contype = 'c'), '')
         WHEN 'c' THEN (SELECT string_agg(quote_ident(a.attname) || ' ' || format_type(a.atttypid, a.atttypmod),
                                          ', ' ORDER BY a.attnum)
                          FROM pg_attribute a
                         WHERE a.attrelid = t.typrelid AND a.attnum > 0 AND NOT a.attisdropped)
       END,
       array_to_json(ARRAY(SELECT e.enumlabel::text FROM pg_enum e
                            WHERE e.enumtypid = t.oid ORDER BY e.enumsortorder))::text
  FROM pg_type t
  JOIN pg_namespace n ON n.oid = t.typnamespace
  LEFT JOIN pg_class c ON c.oid = t.typrelid
 WHERE n.nspname = $1 AND (t.typtype IN ('e', 'd') OR t.typtype = 'c' AND c.relkind = 'c')
   AND NOT EXISTS (SELECT 1 FROM pg_depend d
                    WHERE d.classid = 'pg_type'::regclass AND d.objid = t.oid AND d.deptype = 'e')
 ORDER BY t.typname;
