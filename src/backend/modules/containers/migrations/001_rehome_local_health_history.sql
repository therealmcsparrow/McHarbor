-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

CREATE TABLE IF NOT EXISTS container_history_rehome (
    container_id   TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL
);

DELETE FROM container_history_rehome;

INSERT INTO container_history_rehome (container_id, environment_id)
SELECT ev.container_id, MIN(ev.environment_id)
  FROM (
        SELECT container_id, environment_id FROM container_state_samples WHERE environment_id IS NOT NULL
        UNION
        SELECT container_id, environment_id FROM container_health_probes WHERE environment_id IS NOT NULL
        UNION
        SELECT container_id, environment_id FROM container_uptime_daily WHERE environment_id IS NOT NULL
       ) ev
 GROUP BY ev.container_id
HAVING COUNT(DISTINCT ev.environment_id) = 1;

INSERT INTO container_history_rehome (container_id, environment_id)
SELECT DISTINCT orphan.container_id, local_env.id
  FROM (
        SELECT container_id FROM container_state_samples WHERE environment_id IS NULL
        UNION
        SELECT container_id FROM container_health_probes WHERE environment_id IS NULL
        UNION
        SELECT container_id FROM container_uptime_daily WHERE environment_id IS NULL
       ) orphan,
       (
        SELECT e.id
          FROM environments e
         WHERE e.connection_type = 'socket'
           AND e.id = (SELECT o.id FROM environments o ORDER BY o.is_default DESC, o.created_at ASC LIMIT 1)
       ) local_env
 WHERE orphan.container_id NOT IN (
        SELECT container_id FROM container_state_samples WHERE environment_id IS NOT NULL
        UNION
        SELECT container_id FROM container_health_probes WHERE environment_id IS NOT NULL
        UNION
        SELECT container_id FROM container_uptime_daily WHERE environment_id IS NOT NULL
       );

UPDATE container_state_samples
   SET environment_id = (SELECT r.environment_id FROM container_history_rehome r WHERE r.container_id = container_state_samples.container_id)
 WHERE environment_id IS NULL
   AND container_id IN (SELECT container_id FROM container_history_rehome);

UPDATE container_health_probes
   SET environment_id = (SELECT r.environment_id FROM container_history_rehome r WHERE r.container_id = container_health_probes.container_id)
 WHERE environment_id IS NULL
   AND container_id IN (SELECT container_id FROM container_history_rehome);

UPDATE container_uptime_daily
   SET environment_id = (SELECT r.environment_id FROM container_history_rehome r WHERE r.container_id = container_uptime_daily.container_id)
 WHERE environment_id IS NULL
   AND container_id IN (SELECT container_id FROM container_history_rehome);

DROP TABLE container_history_rehome;
