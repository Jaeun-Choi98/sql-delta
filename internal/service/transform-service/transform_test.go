package transformservice

import (
	"strings"
	"testing"

	"sqldelta/internal/config"
)

func run(t *testing.T, db, script string, ts config.Tablespaces, schema string) *Result {
	t.Helper()
	r, err := Transform(script, Options{DBType: db, Tablespaces: ts, Schema: schema})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func mustContain(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q\n--- output ---\n%s", w, out)
		}
	}
}

func mustNotContain(t *testing.T, out string, bads ...string) {
	t.Helper()
	for _, b := range bads {
		if strings.Contains(out, b) {
			t.Errorf("unexpected %q\n--- output ---\n%s", b, out)
		}
	}
}

var ts = config.Tablespaces{Table: "APP_DATA", Index: "APP_IDX"}

func TestOracleTablespaceAndSchema(t *testing.T) {
	in := `-- 주석: CREATE TABLE fake (x NUMBER);
SET DEFINE OFF
CREATE TABLE "T_NEW" (
  "ID" NUMBER(10) NOT NULL,
  "CODE" VARCHAR2(10) UNIQUE,
  "MEMO" VARCHAR2(100) DEFAULT 'UNIQUE; (x)',
  CONSTRAINT "PK_NEW" PRIMARY KEY ("ID"),
  CONSTRAINT "FK_NEW" FOREIGN KEY ("CODE") REFERENCES "T_REF" ("CODE")
)
PARTITION BY RANGE ("ID") (
  PARTITION "P1" VALUES LESS THAN (100) TABLESPACE OLD_PART,
  PARTITION "P2" VALUES LESS THAN (MAXVALUE)
);
create table t_old (id number primary key using index tablespace users pctfree 10, v varchar2(10)) tablespace users;
CREATE UNIQUE INDEX ix_a ON t_old (v) LOCAL;
CREATE INDEX "IX_B" ON "T_OLD" (UPPER("V")) TABLESPACE USERS NOLOGGING;
ALTER TABLE "T_OLD" ADD CONSTRAINT "UK_V" UNIQUE ("V");
ALTER TABLE t_old ADD CONSTRAINT uk_x UNIQUE (v) USING INDEX (CREATE UNIQUE INDEX ux ON t_old (v));
ALTER TABLE t_old ADD CONSTRAINT uk_y UNIQUE (v) USING INDEX ix_existing;
ALTER TABLE t_old DROP UNIQUE (v);
ALTER TABLE t_old DROP PRIMARY KEY;
COMMENT ON TABLE "T_OLD" IS 'CREATE TABLE x (a number);';
COMMENT ON COLUMN "T_OLD"."V" IS '값';
CREATE SEQUENCE "SEQ_A" START WITH 1;
CREATE OR REPLACE FORCE VIEW "V_A" ("ID") AS SELECT id FROM t_old;
CREATE OR REPLACE PROCEDURE "P_A" AS
BEGIN
  INSERT INTO t_old (id) VALUES (1);
  EXECUTE IMMEDIATE 'CREATE TABLE tmp (a number)';
END;
/
CREATE OR REPLACE TRIGGER "TRG_A" BEFORE INSERT OR UPDATE OF v ON "T_OLD" FOR EACH ROW
BEGIN
  :NEW.v := UPPER(:NEW.v);
END;
/
BEGIN
  DBMS_SCHEDULER.CREATE_JOB(job_name => 'JOB_A', job_type => 'PLSQL_BLOCK', job_action => 'BEGIN NULL; END;');
END;
/
BEGIN
  DBMS_OUTPUT.PUT_LINE('x');
END;
/
CREATE GLOBAL TEMPORARY TABLE gtt (a NUMBER) ON COMMIT DELETE ROWS;
CREATE TABLE ctas AS SELECT * FROM t_old;
DROP TABLE app_old.t_gone CASCADE CONSTRAINTS;
EXIT
`
	r := run(t, "oracle", in, ts, "APP")
	out := r.Script
	t.Log("\n" + out)

	mustContain(t, out,
		"-- 주석: CREATE TABLE fake (x NUMBER);", // 주석은 그대로
		"SET DEFINE OFF\nCREATE TABLE \"APP\".\"T_NEW\" (",
		`"CODE" VARCHAR2(10) UNIQUE USING INDEX TABLESPACE APP_IDX,`,
		`DEFAULT 'UNIQUE; (x)'`,
		`CONSTRAINT "PK_NEW" PRIMARY KEY ("ID") USING INDEX TABLESPACE APP_IDX,`,
		`REFERENCES "APP"."T_REF" ("CODE")`,
		")\nTABLESPACE APP_DATA\nPARTITION BY RANGE",
		"TABLESPACE OLD_PART", // 파티션 개별 지정은 유지
		"create table APP.t_old (id number primary key using index tablespace APP_IDX pctfree 10, v varchar2(10)) tablespace APP_DATA;",
		"CREATE UNIQUE INDEX APP.ix_a ON APP.t_old (v) TABLESPACE APP_IDX LOCAL;",
		`CREATE INDEX "APP"."IX_B" ON "APP"."T_OLD" (UPPER("V")) TABLESPACE APP_IDX NOLOGGING;`,
		`ALTER TABLE "APP"."T_OLD" ADD CONSTRAINT "UK_V" UNIQUE ("V") USING INDEX TABLESPACE APP_IDX;`,
		"USING INDEX (CREATE UNIQUE INDEX APP.ux ON APP.t_old (v) TABLESPACE APP_IDX);",
		"ADD CONSTRAINT uk_y UNIQUE (v) USING INDEX ix_existing;",
		"ALTER TABLE APP.t_old DROP UNIQUE (v);",
		"ALTER TABLE APP.t_old DROP PRIMARY KEY;",
		`COMMENT ON TABLE "APP"."T_OLD" IS 'CREATE TABLE x (a number);';`,
		`COMMENT ON COLUMN "APP"."T_OLD"."V" IS '값';`,
		`CREATE SEQUENCE "APP"."SEQ_A"`,
		`CREATE OR REPLACE FORCE VIEW "APP"."V_A" ("ID") AS SELECT id FROM t_old;`, // 본문은 그대로
		`CREATE OR REPLACE PROCEDURE "APP"."P_A" AS`,
		"INSERT INTO t_old (id) VALUES (1);",
		"EXECUTE IMMEDIATE 'CREATE TABLE tmp (a number)';",
		`CREATE OR REPLACE TRIGGER "APP"."TRG_A" BEFORE INSERT OR UPDATE OF v ON "APP"."T_OLD" FOR EACH ROW`,
		"job_name => 'APP.JOB_A'",
		"DBMS_OUTPUT.PUT_LINE('x');",
		"CREATE GLOBAL TEMPORARY TABLE APP.gtt (a NUMBER) ON COMMIT DELETE ROWS;",
		"CREATE TABLE APP.ctas AS SELECT * FROM t_old;",
		"DROP TABLE APP.t_gone CASCADE CONSTRAINTS;",
		"EXIT",
	)
	mustNotContain(t, out, "tablespace users", "DROP UNIQUE (v) USING", "TEMPORARY TABLE APP.gtt (a NUMBER) ON COMMIT DELETE ROWS\nTABLESPACE")
	if strings.Count(out, "TABLESPACE APP_DATA") != 1 || strings.Count(out, "tablespace APP_DATA") != 1 {
		t.Errorf("table tablespace count")
	}

	w := strings.Join(r.Warnings, "\n")
	mustContain(t, w, "파티션/LOB", "임시 테이블", "AS SELECT", "PL/SQL 블록(BEGIN/DECLARE) 1개")
	if r.Statements != 20 || r.Changed != 19 {
		t.Errorf("statements=%d changed=%d", r.Statements, r.Changed)
	}
}

func TestOracleOnlyOneOption(t *testing.T) {
	in := "CREATE TABLE t (id NUMBER PRIMARY KEY);\nCREATE INDEX ix ON t (id);\n"
	out := run(t, "oracle", in, config.Tablespaces{Index: "IDX"}, "").Script
	if out != "CREATE TABLE t (id NUMBER PRIMARY KEY USING INDEX TABLESPACE IDX);\nCREATE INDEX ix ON t (id) TABLESPACE IDX;\n" {
		t.Errorf("index only:\n%s", out)
	}
	out = run(t, "oracle", in, config.Tablespaces{}, "S").Script
	if out != "CREATE TABLE S.t (id NUMBER PRIMARY KEY);\nCREATE INDEX S.ix ON S.t (id);\n" {
		t.Errorf("schema only:\n%s", out)
	}
	r := run(t, "oracle", in, config.Tablespaces{}, "")
	if r.Script != in || r.Changed != 0 || r.Statements != 2 {
		t.Errorf("no option should not change: %+v", r)
	}
}

func TestMariaSchema(t *testing.T) {
	in := "CREATE TABLE `t_a` (\n" +
		"  `id` int NOT NULL,\n" +
		"  `ref` int,\n" +
		"  `note` varchar(10) DEFAULT 'CREATE TABLE x;',\n" +
		"  PRIMARY KEY (`id`),\n" +
		"  CONSTRAINT `fk` FOREIGN KEY (`ref`) REFERENCES `t_b` (`id`)\n" +
		");\n" +
		"CREATE TABLE IF NOT EXISTS old.t_c LIKE t_a;\n" +
		"CREATE UNIQUE INDEX `ux` ON `t_a` (`ref`);\n" +
		"ALTER TABLE `t_a` ADD CONSTRAINT `fk2` FOREIGN KEY (`ref`) REFERENCES `t_b` (`id`);\n" +
		"# 주석 DROP TABLE x;\n" +
		"CREATE OR REPLACE ALGORITHM=UNDEFINED DEFINER=`root`@`%` SQL SECURITY DEFINER VIEW `v_a` AS select `id` from `t_a`;\n" +
		"DELIMITER $$\n" +
		"CREATE DEFINER=`root`@`%` PROCEDURE `p_a`()\nBEGIN\n  INSERT INTO t_a (id) VALUES (1);\n  DROP TABLE IF EXISTS tmp;\nEND$$\n" +
		"CREATE TRIGGER `trg` BEFORE INSERT ON `t_a` FOR EACH ROW SET NEW.ref = 1$$\n" +
		"CREATE EVENT IF NOT EXISTS `ev` ON SCHEDULE EVERY 1 DAY DO DELETE FROM t_a$$\n" +
		"DELIMITER ;\n" +
		"DROP INDEX `ux` ON `t_a`;\n" +
		"DROP TABLE IF EXISTS `t_x`, t_y;\n" +
		"RENAME TABLE t_a TO t_z;\n" +
		"CREATE SEQUENCE s1 START WITH 1;\n"
	r := run(t, "maria", in, ts, "app2")
	out := r.Script
	t.Log("\n" + out)
	mustContain(t, out,
		"USE `app2`;\nCREATE TABLE `app2`.`t_a` (",
		"DEFAULT 'CREATE TABLE x;'",
		"REFERENCES `app2`.`t_b` (`id`)\n);",
		"CREATE TABLE IF NOT EXISTS app2.t_c LIKE app2.t_a;",
		"CREATE UNIQUE INDEX `ux` ON `app2`.`t_a` (`ref`);",
		"ALTER TABLE `app2`.`t_a` ADD CONSTRAINT `fk2` FOREIGN KEY (`ref`) REFERENCES `app2`.`t_b` (`id`);",
		"# 주석 DROP TABLE x;",
		"SQL SECURITY DEFINER VIEW `app2`.`v_a` AS select `id` from `t_a`;",
		"PROCEDURE `app2`.`p_a`()",
		"INSERT INTO t_a (id) VALUES (1);\n  DROP TABLE IF EXISTS tmp;\nEND$$",
		"CREATE TRIGGER `app2`.`trg` BEFORE INSERT ON `app2`.`t_a` FOR EACH ROW",
		"CREATE EVENT IF NOT EXISTS `app2`.`ev` ON SCHEDULE EVERY 1 DAY DO DELETE FROM t_a$$",
		"DROP INDEX `ux` ON `app2`.`t_a`;",
		"DROP TABLE IF EXISTS `app2`.`t_x`, app2.t_y;",
		"RENAME TABLE app2.t_a TO app2.t_z;",
		"CREATE SEQUENCE app2.s1",
	)
	mustNotContain(t, out, "TABLESPACE", "`app2`.`ux`")
	mustContain(t, strings.Join(r.Warnings, "\n"), "Oracle 에서만", "USE `app2`;")

	// 이미 USE 가 있으면 그 이름을 바꾸고 맨 앞에 넣지 않는다
	out = run(t, "maria", "USE old;\nCREATE TABLE t (a int);\n", config.Tablespaces{}, "app2").Script
	if out != "USE app2;\nCREATE TABLE app2.t (a int);\n" {
		t.Errorf("use rewrite:\n%s", out)
	}
	if r.Statements != 12 || r.Changed != 12 {
		t.Errorf("statements=%d changed=%d", r.Statements, r.Changed)
	}
}

func TestInvalidType(t *testing.T) {
	if _, err := Transform("x", Options{DBType: "pg"}); err == nil {
		t.Fatal("expected error")
	}
}
