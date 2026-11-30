#!/bin/bash
set -e

# 导入单个 SQL 文件,并输出清晰的导入进度
import_sql() {
  local file="$1"
  local desc="$2"

  echo "=================================================================="
  echo "[IMPORT] 开始导入: ${file} (${desc})"
  echo "=================================================================="

  mysql -h "${MYSQL_HOST}" -P "${MYSQL_PORT}" -u "${MYSQL_USERNAME}" -p"${MYSQL_PASSWORD}" --default-character-set=utf8mb4 -D "${MYSQL_DATABASE}" < "/sql/${file}"

  echo "[SUCCESS] 导入完成: ${file}"
  echo ""
}

echo "===== 开始执行数据库初始化 SQL 导入 ====="
echo "目标数据库: ${MYSQL_DATABASE} @ ${MYSQL_HOST}:${MYSQL_PORT}"
echo ""

import_sql "notice_template_examples.sql" "通知模版"
import_sql "rule_template_groups.sql" "告警规则模版组"
import_sql "rule_templates.sql" "告警规则模版"
import_sql "tenants.sql" "租户"
import_sql "tenants_linked_users.sql" "租户关联用户表"

echo "===== 全部 SQL 导入完成 ====="
