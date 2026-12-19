package rebac

import (
	"context"

	domain "github.com/guliangiam/guliangiam/internal/domain/rebac"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/pgerror"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/querykit"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// CreateTuplesBatch 用单条多行 CTE 完成同 namespace 批量写入（BE-D-18）：
// revision_counter 只 bump 一次；ON CONFLICT DO NOTHING 保持逐键幂等，
// 冲突行保留原 zookie 并按键回读——与单条 CreateTuple 的回退路径一致。
func (r Repository) CreateTuplesBatch(ctx context.Context, tuples []*domain.Tuple) error {
	if len(tuples) == 0 {
		return nil
	}
	orgID, nsID := tuples[0].OrganizationID, tuples[0].NamespaceID
	for _, t := range tuples[1:] {
		if t.OrganizationID != orgID || t.NamespaceID != nsID {
			return apperrors.NewInvalidArgument("batch tuples must share one organization and namespace")
		}
	}

	// INSERT 与 ON CONFLICT 必须留在同一 SQL 字面量内：重放门禁的仲裁目标扫描
	// 按字面量独立解析，拆成两段会让冲突子句无法归属表名（validate_schema_replay）。
	// 每行的参数序号由 querykit.Stmt 自己数：$1/$2 是 CTE 已绑定的 namespace 和
	// organization，其余按行递增，并用 Ref 复用前缀参数。
	stmt := querykit.NewStmt(querykit.Postgres)
	stmt.Write(`
WITH bump AS (
  UPDATE guliangiam.relation_namespaces
  SET revision_counter = revision_counter + 1
  WHERE id = `)
	stmt.Bind(nsID)
	stmt.Write(` AND organization_id = `)
	stmt.Bind(orgID)
	stmt.Write(`
  RETURNING revision_counter
)
INSERT INTO guliangiam.relation_tuples
  (id, organization_id, namespace_id, subject, subject_relation, relation, object, zookie, created_at)
VALUES `)
	for i, t := range tuples {
		if i > 0 {
			stmt.Write(", ")
		}
		stmt.Write("(")
		stmt.Bind(t.ID)
		stmt.Write(", ")
		stmt.Ref(2) // organization_id
		stmt.Write(", ")
		stmt.Ref(1) // namespace_id
		stmt.Write(", ")
		stmt.Bind(t.Subject)
		stmt.Write(", ")
		stmt.Bind(t.SubjectRelation)
		stmt.Write(", ")
		stmt.Bind(t.Relation)
		stmt.Write(", ")
		stmt.Bind(t.Object)
		stmt.Write(", (SELECT bump.revision_counter FROM bump), now())")
	}
	stmt.Write(`
ON CONFLICT (organization_id, namespace_id, subject, relation, object) DO NOTHING
RETURNING id, organization_id, namespace_id, subject, subject_relation, relation, object, zookie, created_at`)
	if err := stmt.Err(); err != nil {
		return apperrors.WrapInternalf(err, "build tuple batch statement")
	}
	query, stmtArgs := stmt.SQL()

	rows, err := r.db.Query(ctx, query, stmtArgs...)
	if err != nil {
		return pgerror.Map(err, tupleConstraints...)
	}
	defer rows.Close()
	inserted := make(map[string]*domain.Tuple, len(tuples))
	for rows.Next() {
		var scanned dbTuple
		if err := rows.Scan(
			&scanned.ID, &scanned.OrganizationID, &scanned.NamespaceID,
			&scanned.Subject, &scanned.SubjectRelation, &scanned.Relation,
			&scanned.Object, &scanned.Zookie, &scanned.CreatedAt,
		); err != nil {
			return pgerror.Map(err, tupleConstraints...)
		}
		d := scanned.toDomain()
		inserted[tupleBatchKey(d)] = d
	}
	if err := rows.Err(); err != nil {
		return pgerror.Map(err, tupleConstraints...)
	}

	for _, t := range tuples {
		if found, ok := inserted[tupleBatchKey(t)]; ok {
			*t = *found
			continue
		}
		var scanned dbTuple
		err := r.db.QueryRow(ctx, queryGetTupleByKey, orgID, nsID, t.Subject, t.Relation, t.Object).Scan(
			&scanned.ID, &scanned.OrganizationID, &scanned.NamespaceID,
			&scanned.Subject, &scanned.SubjectRelation, &scanned.Relation,
			&scanned.Object, &scanned.Zookie, &scanned.CreatedAt,
		)
		if err != nil {
			return pgerror.Map(err, tupleConstraints...)
		}
		*t = *scanned.toDomain()
	}
	return nil
}

func tupleBatchKey(t *domain.Tuple) string {
	sr := ""
	if t.SubjectRelation != nil {
		sr = *t.SubjectRelation
	}
	return t.Subject + "\x00" + sr + "\x00" + t.Relation + "\x00" + t.Object
}
