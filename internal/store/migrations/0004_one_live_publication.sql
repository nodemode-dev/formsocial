UPDATE publications SET state = 'failed', error = 'The server stopped while this post was going out. Check the platform before publishing again, in case it went out.', finished_at = CAST(strftime('%s','now') AS INTEGER) * 1000 WHERE dry_run = 0 AND state IN ('queued','running');

UPDATE publications SET state = 'failed', error = 'This text was sent to the platform more than once. Check the account before publishing again.', finished_at = CAST(strftime('%s','now') AS INTEGER) * 1000 WHERE dry_run = 0 AND state = 'pending' AND EXISTS (SELECT 1 FROM publications n WHERE n.variant_id = publications.variant_id AND n.dry_run = 0 AND n.state = 'pending' AND (n.created_at > publications.created_at OR (n.created_at = publications.created_at AND n.id > publications.id)));

CREATE UNIQUE INDEX publications_one_live ON publications (variant_id) WHERE state IN ('queued','running','pending') AND dry_run = 0;
