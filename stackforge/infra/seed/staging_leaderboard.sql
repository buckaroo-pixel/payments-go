-- Демо-лидерборд стейджинга: двенадцать соперников с историей за три
-- прошедших месяца и текущий, рейтинговые дуэли с настоящей цепочкой Эло,
-- закрытые сезоны и снимок лестниц на понедельник — чтобы экран лидерборда
-- (лестницы додзё и Эло, «неделя», сёгун сезона, «Твоё место», «Прошлые
-- сезоны») выглядел как в прототипе, а не как таблица из трёх строк.
--
-- Запускается ТРЕТЬИМ тем же джобом seed:staging: после infra/seed/staging.sql
-- (демо-аккаунты) и infra/seed/staging_content.sql (миссии додзё, на которые
-- ссылаются сдачи этого файла по slug). Не миграция: схему не меняет, на прод
-- не накатывается. Пароль соперников — тот же :'pw_hash', что у демо-аккаунтов.
--
-- Все даты — относительно date_trunc('month', now()) и понедельника текущей
-- недели (UTC): окна m3/m2/m1 — три прошедших месяца, cur — текущий месяц до
-- понедельника, wk — текущая неделя до момента запуска.
--
-- Идемпотентно: соперники ищутся по email, сдача вставляется, только если у
-- пользователя ещё нет зачтённой сдачи этой задачи, дуэли — только если между
-- соперниками их ещё не было, лента — только тем, у кого её ещё нет. Итоги
-- трёх прошедших сезонов и снимок текущей недели каждый раз пересчитываются
-- заново — ровно так, как их посчитал бы сам seasons (command.Sync): это
-- чистая функция сдач и дуэлей на границу, а этот файл задним числом добавляет
-- сдачи и дуэли в уже прошедшие окна, и замороженные раньше итоги без него
-- разошлись бы с ними.
--
-- Решения, которые не видны из кода:
--   * Сдачи — только миссии додзё с кодом (вне курсов): не трогают энроллы,
--     прогресс и уроки. Код — эталонное решение, прогнанное на всех
--     тест-кейсах задачи из staging_content.sql; результаты по тестам — все
--     зачтены, как их сохраняет submissions.SaveTestResults.
--   * Дуэли — без сдач с duel_id: иначе победы в дуэлях сами становились бы
--     первыми прохождениями и лестница очков додзё у всех схлопнулась бы в
--     «решил всё». Рейтинг считается здесь же по формуле duelsdomain.EloDelta
--     (K = 32, округление от нуля) по порядку finished_at, от 1000 у каждого;
--     core.duel_ratings — конец цепочки.
--   * Лента активности соперников — проекция по тем же правилам, что
--     activity.RecordSubmissionPassed/RecordDuelFinished: «сдана задача» с
--     приростом очков, «ранг вырос — N кю» при переходе порога, «дуэль
--     сыграна — победа/поражение» с ±Эло, «ранг вырос — N дан» у победителя,
--     когда дан выше прежнего. Вставляется одним запросом в хронологическом
--     порядке (лента читается по id), снимок ранга приводится к итогу.
--   * demo_student, demo_rival и demo_rival2 попадают в итоги прошлых
--     сезонов через несколько сдач миссий в прошлых месяцах — задач, которых
--     у них нет в staging_content.sql, и ровно столько очков, чтобы ступень
--     кю не сменилась (ранговые строки их ленты остаются верными). Этим
--     сдачам и их дуэлям строк ленты не пишется: их лента начинается с
--     staging_content.sql, а более ранняя история, как и у настоящих
--     пользователей до появления ленты, в неё не попадает. В дуэлях они
--     участвуют, только если у них ещё нет своей рейтинговой истории на
--     стейджинге — чужую настоящую цепочку Эло сид не переписывает.
--   * demo_fresh не трогается — экран «первого дня» остаётся демонстрируемым.
--   * Ник занят кем-то другим (уникален без учёта регистра) — соперник
--     получает ник с суффиксом _sf, связь везде по email.

\set ON_ERROR_STOP on
BEGIN;
SET LOCAL TIME ZONE 'UTC';

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM core.users WHERE email = 'demo.student@stackforge.test')
     OR NOT EXISTS (SELECT 1 FROM core.tasks WHERE slug = 'dojo-rack-cables' AND course_id IS NULL) THEN
    RAISE EXCEPTION 'сначала примените infra/seed/staging.sql и infra/seed/staging_content.sql';
  END IF;
END $$;

-- Копии tasksdomain.Difficulty.Points, лестницы кю и дан-лестницы rankdomain
-- (временные функции сессии, в схему core ничего не пишется).
CREATE FUNCTION pg_temp.seed_points(difficulty text) RETURNS int LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE difficulty WHEN 'easy' THEN 2 WHEN 'medium' THEN 5 WHEN 'hard' THEN 10 WHEN 'expert' THEN 20 ELSE 0 END
$$;
CREATE FUNCTION pg_temp.seed_kyu(points int) RETURNS int LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE WHEN points >= 620 THEN 1 WHEN points >= 460 THEN 2 WHEN points >= 330 THEN 3
              WHEN points >= 230 THEN 4 WHEN points >= 150 THEN 5 WHEN points >= 90 THEN 6
              WHEN points >= 50 THEN 7 WHEN points >= 25 THEN 8 WHEN points >= 10 THEN 9 ELSE 10 END
$$;
CREATE FUNCTION pg_temp.seed_dan(rating int) RETURNS int LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE WHEN rating >= 2000 THEN 7 WHEN rating >= 1800 THEN 6 WHEN rating >= 1600 THEN 5
              WHEN rating >= 1450 THEN 4 WHEN rating >= 1300 THEN 3 WHEN rating >= 1200 THEN 2
              WHEN rating >= 1100 THEN 1 END
$$;

-- Момент внутри окна: доля f от его начала до конца.
CREATE FUNCTION pg_temp.seed_at(win text, f double precision) RETURNS timestamptz LANGUAGE sql STABLE AS $$
  WITH b AS (SELECT date_trunc('month', now()) AS ms, greatest(date_trunc('month', now()), date_trunc('week', now())) AS ws)
  SELECT CASE win
    WHEN 'm3'  THEN ms - interval '3 months' + f * ((ms - interval '2 months') - (ms - interval '3 months'))
    WHEN 'm2'  THEN ms - interval '2 months' + f * ((ms - interval '1 month') - (ms - interval '2 months'))
    WHEN 'm1'  THEN ms - interval '1 month'  + f * (ms - (ms - interval '1 month'))
    WHEN 'cur' THEN ms + f * (ws - ms)
    WHEN 'wk'  THEN ws + f * (now() - ws)
  END
  FROM b
$$;

-- 1. Соперники.
CREATE TEMP TABLE seed_players (nick text, email text, first_name text, last_name text) ON COMMIT DROP;
INSERT INTO seed_players VALUES
  ('taka_no_me', 'taka.no.me@stackforge.test', 'Такахиро', 'Мори'),
  ('shinobi_ops', 'shinobi.ops@stackforge.test', 'Семён', 'Широков'),
  ('kuro_hako', 'kuro.hako@stackforge.test', 'Кирилл', 'Курочкин'),
  ('bishamon_dev', 'bishamon.dev@stackforge.test', 'Богдан', 'Шамонин'),
  ('oni_grep', 'oni.grep@stackforge.test', 'Олег', 'Онищенко'),
  ('yuki_ops', 'yuki.ops@stackforge.test', 'Юлия', 'Кимова'),
  ('hana_py', 'hana.py@stackforge.test', 'Анна', 'Ханова'),
  ('sora_net', 'sora.net@stackforge.test', 'Софья', 'Ратникова'),
  ('kage_sh', 'kage.sh@stackforge.test', 'Карен', 'Гезалян'),
  ('mizu_stack', 'mizu.stack@stackforge.test', 'Милана', 'Зуева'),
  ('tetsu_ci', 'tetsu.ci@stackforge.test', 'Тимур', 'Цуканов'),
  ('ren_git', 'ren.git@stackforge.test', 'Ренат', 'Гитов')
;

INSERT INTO core.users (email, password_hash, role, email_verified, nickname, first_name, last_name)
SELECT p.email, :'pw_hash', 'student', true,
       CASE WHEN EXISTS (SELECT 1 FROM core.users u WHERE lower(u.nickname) = lower(p.nick)) THEN p.nick || '_sf' ELSE p.nick END,
       p.first_name, p.last_name
FROM seed_players p
WHERE NOT EXISTS (SELECT 1 FROM core.users u WHERE u.email = p.email)
ON CONFLICT (email) DO NOTHING;

-- Кто есть кто: ник плана → пользователь. new — соперник этого файла,
-- quiet — у него ещё нет ленты (её напишет шаг 5), rated — у демо-аккаунта
-- уже есть своя рейтинговая история (в дуэлях сида он не участвует).
CREATE TEMP TABLE seed_uid (nick text PRIMARY KEY, user_id bigint, is_new bool, quiet bool, rated bool) ON COMMIT DROP;
INSERT INTO seed_uid
SELECT p.nick, u.id, true, NOT EXISTS (SELECT 1 FROM core.activity a WHERE a.user_id = u.id), false
FROM seed_players p JOIN core.users u ON u.email = p.email;
INSERT INTO seed_uid
SELECT v.nick, u.id, false, false,
       EXISTS (SELECT 1 FROM core.duel_ratings r WHERE r.user_id = u.id)
       OR EXISTS (SELECT 1 FROM core.duels d WHERE d.mode = 'ranked' AND u.id IN (d.challenger_id, d.opponent_id))
FROM (VALUES ('demo_student', 'demo.student@stackforge.test'), ('demo_rival', 'demo.rival@stackforge.test'),
             ('demo_rival2', 'demo.rival2@stackforge.test')) AS v(nick, email)
JOIN core.users u ON u.email = v.email;

-- 2. Эталонные решения миссий (проверены на всех тест-кейсах задач).
CREATE TEMP TABLE seed_solutions (slug text PRIMARY KEY, code text) ON COMMIT DROP;
INSERT INTO seed_solutions VALUES
  ('demo-mission-reverse', $sf$s = input()
print(s[::-1])
$sf$),
  ('demo-mission-words', $sf$import sys

print(len(sys.stdin.read().split()))
$sf$),
  ('dojo-rle', $sf$s = input()
out = []
i = 0
while i < len(s):
    j = i
    while j < len(s) and s[j] == s[i]:
        j += 1
    out.append(s[i] + (str(j - i) if j - i > 1 else ""))
    i = j
print("".join(out))
$sf$),
  ('dojo-top-ip', $sf$import sys

lines = sys.stdin.read().split("\n")
n, k = map(int, lines[0].split())
counts = {}
for line in lines[1:1 + n]:
    ip = line.split(" ", 1)[0]
    counts[ip] = counts.get(ip, 0) + 1
top = sorted(counts.items(), key=lambda kv: (-kv[1], tuple(map(int, kv[0].split(".")))))
for ip, c in top[:k]:
    print(ip, c)
$sf$),
  ('dojo-roman', $sf$VALUES = [(1000, "M"), (900, "CM"), (500, "D"), (400, "CD"), (100, "C"), (90, "XC"),
          (50, "L"), (40, "XL"), (10, "X"), (9, "IX"), (5, "V"), (4, "IV"), (1, "I")]
DIGIT = {"I": 1, "V": 5, "X": 10, "L": 50, "C": 100, "D": 500, "M": 1000}


def to_roman(x):
    out = []
    for value, sym in VALUES:
        while x >= value:
            out.append(sym)
            x -= value
    return "".join(out)


def from_roman(s):
    total = 0
    for i, ch in enumerate(s):
        v = DIGIT[ch]
        if i + 1 < len(s) and v < DIGIT[s[i + 1]]:
            total -= v
        else:
            total += v
    return total


n = int(input())
for _ in range(n):
    s = input().strip()
    print(to_roman(int(s)) if s.isdigit() else from_roman(s))
$sf$),
  ('dojo-intervals', $sf$import sys

data = sys.stdin.read().split()
n = int(data[0])
segs = sorted((int(data[1 + 2 * i]), int(data[2 + 2 * i])) for i in range(n))
merged = []
for l, r in segs:
    if merged and l <= merged[-1][1]:
        if r > merged[-1][1]:
            merged[-1][1] = r
    else:
        merged.append([l, r])
out = [str(len(merged))] + ["%d %d" % (l, r) for l, r in merged]
print("\n".join(out))
$sf$),
  ('dojo-metro', $sf$import sys
from collections import defaultdict, deque

lines = sys.stdin.read().split("\n")
m = int(lines[0])
graph = defaultdict(set)
for line in lines[1:1 + m]:
    parts = line.split()
    stations = parts[1:1 + int(parts[0])]
    for a, b in zip(stations, stations[1:]):
        if a != b:
            graph[a].add(b)
            graph[b].add(a)
start, finish = lines[1 + m].split()
dist = {start: 0}
queue = deque([start])
while queue:
    cur = queue.popleft()
    if cur == finish:
        break
    for nxt in graph[cur]:
        if nxt not in dist:
            dist[nxt] = dist[cur] + 1
            queue.append(nxt)
print(dist.get(finish, -1))
$sf$),
  ('dojo-build-order', $sf$import heapq
import sys

lines = sys.stdin.read().split("\n")
n = int(lines[0])
deps = {}
for line in lines[1:1 + n]:
    name, _, rest = line.partition(":")
    deps[name.strip()] = rest.split()
waiting = {name: len(set(d)) for name, d in deps.items()}
users = {name: [] for name in deps}
for name, d in deps.items():
    for dep in set(d):
        users[dep].append(name)
heap = [name for name, cnt in waiting.items() if cnt == 0]
heapq.heapify(heap)
order = []
while heap:
    cur = heapq.heappop(heap)
    order.append(cur)
    for user in users[cur]:
        waiting[user] -= 1
        if waiting[user] == 0:
            heapq.heappush(heap, user)
print(" ".join(order) if len(order) == n else "CYCLE")
$sf$),
  ('dojo-delivery', $sf$import heapq
import sys

data = sys.stdin.buffer.read().split()
n, m, s = int(data[0]), int(data[1]), int(data[2])
adj = [[] for _ in range(n + 1)]
pos = 3
for _ in range(m):
    u, v, w = int(data[pos]), int(data[pos + 1]), int(data[pos + 2])
    pos += 3
    adj[u].append((v, w))
    adj[v].append((u, w))
INF = float("inf")
dist = [INF] * (n + 1)
dist[s] = 0
heap = [(0, s)]
while heap:
    d, u = heapq.heappop(heap)
    if d > dist[u]:
        continue
    for v, w in adj[u]:
        nd = d + w
        if nd < dist[v]:
            dist[v] = nd
            heapq.heappush(heap, (nd, v))
q = int(data[pos])
queries = data[pos + 1:pos + 1 + q]
print(" ".join(str(dist[int(x)]) if dist[int(x)] != INF else "-1" for x in queries))
$sf$),
  ('dojo-edit-distance', $sf$import sys

lines = sys.stdin.read().split("\n")
a = lines[0] if len(lines) > 0 else ""
b = lines[1] if len(lines) > 1 else ""
prev = list(range(len(b) + 1))
for i, ca in enumerate(a, 1):
    cur = [i] + [0] * len(b)
    for j, cb in enumerate(b, 1):
        cur[j] = min(prev[j] + 1, cur[j - 1] + 1, prev[j - 1] + (ca != cb))
    prev = cur
print(prev[len(b)])
$sf$),
  ('dojo-stream-median', $sf$import heapq
import sys

data = sys.stdin.read().split()
n = int(data[0])
left, right = [], []
out = []
for x in map(int, data[1:1 + n]):
    if left and x > -left[0]:
        heapq.heappush(right, x)
    else:
        heapq.heappush(left, -x)
    if len(left) > len(right) + 1:
        heapq.heappush(right, -heapq.heappop(left))
    elif len(right) > len(left):
        heapq.heappush(left, -heapq.heappop(right))
    out.append(-left[0])
print(" ".join(map(str, out)))
$sf$),
  ('dojo-rack-cables', $sf$import sys
from itertools import groupby

data = sys.stdin.buffer.read().split()
n, m = int(data[0]), int(data[1])
edges = sorted((int(data[2 + 3 * i + 2]), int(data[2 + 3 * i]), int(data[2 + 3 * i + 1])) for i in range(m))
parent = list(range(n + 1))


def find(x):
    while parent[x] != x:
        parent[x] = parent[parent[x]]
        x = parent[x]
    return x


total, used, unique = 0, 0, True
for w, group in groupby(edges, key=lambda e: e[0]):
    group = list(group)
    candidates = sum(1 for _, u, v in group if find(u) != find(v))
    merged = 0
    for _, u, v in group:
        ru, rv = find(u), find(v)
        if ru != rv:
            parent[ru] = rv
            merged += 1
            total += w
    used += merged
    if candidates > merged:
        unique = False
if used != n - 1:
    print(-1)
else:
    print(total, "UNIQUE" if unique else "MULTIPLE")
$sf$)
;

-- 3. Зачтённые сдачи: (ник, миссия, окно, доля окна).
CREATE TEMP TABLE seed_passes (nick text, slug text, win text, f double precision) ON COMMIT DROP;
INSERT INTO seed_passes VALUES
  ('taka_no_me', 'demo-mission-reverse', 'm3', 0.2067),
  ('taka_no_me', 'demo-mission-words', 'm3', 0.5),
  ('taka_no_me', 'dojo-rle', 'm3', 0.7933),
  ('taka_no_me', 'dojo-top-ip', 'm2', 0.269),
  ('taka_no_me', 'dojo-roman', 'm2', 0.709),
  ('taka_no_me', 'dojo-intervals', 'm1', 0.192),
  ('taka_no_me', 'dojo-metro', 'm1', 0.4853),
  ('taka_no_me', 'dojo-build-order', 'm1', 0.7787),
  ('taka_no_me', 'dojo-delivery', 'cur', 0.17),
  ('taka_no_me', 'dojo-rack-cables', 'cur', 0.39),
  ('taka_no_me', 'dojo-stream-median', 'cur', 0.61),
  ('taka_no_me', 'dojo-edit-distance', 'cur', 0.83),
  ('shinobi_ops', 'demo-mission-reverse', 'm3', 0.159),
  ('shinobi_ops', 'demo-mission-words', 'm3', 0.3057),
  ('shinobi_ops', 'dojo-top-ip', 'm3', 0.4523),
  ('shinobi_ops', 'dojo-roman', 'm3', 0.599),
  ('shinobi_ops', 'dojo-metro', 'm3', 0.7457),
  ('shinobi_ops', 'dojo-delivery', 'm3', 0.8923),
  ('shinobi_ops', 'dojo-rle', 'm2', 0.346),
  ('shinobi_ops', 'dojo-intervals', 'm2', 0.786),
  ('shinobi_ops', 'dojo-build-order', 'm1', 0.61),
  ('shinobi_ops', 'dojo-edit-distance', 'cur', 0.357),
  ('shinobi_ops', 'dojo-stream-median', 'cur', 0.797),
  ('kuro_hako', 'demo-mission-reverse', 'm3', 0.203),
  ('kuro_hako', 'dojo-rle', 'm3', 0.643),
  ('kuro_hako', 'demo-mission-words', 'm2', 0.104),
  ('kuro_hako', 'dojo-top-ip', 'm2', 0.2507),
  ('kuro_hako', 'dojo-roman', 'm2', 0.3973),
  ('kuro_hako', 'dojo-intervals', 'm2', 0.544),
  ('kuro_hako', 'dojo-metro', 'm2', 0.6907),
  ('kuro_hako', 'dojo-edit-distance', 'm2', 0.8373),
  ('kuro_hako', 'dojo-delivery', 'm1', 0.676),
  ('kuro_hako', 'dojo-build-order', 'cur', 0.346),
  ('kuro_hako', 'dojo-rack-cables', 'wk', 0.676),
  ('bishamon_dev', 'demo-mission-words', 'm3', 0.236),
  ('bishamon_dev', 'dojo-rle', 'm3', 0.5293),
  ('bishamon_dev', 'dojo-top-ip', 'm3', 0.8227),
  ('bishamon_dev', 'demo-mission-reverse', 'm2', 0.313),
  ('bishamon_dev', 'dojo-roman', 'm2', 0.753),
  ('bishamon_dev', 'dojo-intervals', 'm1', 0.302),
  ('bishamon_dev', 'dojo-metro', 'm1', 0.742),
  ('bishamon_dev', 'dojo-delivery', 'cur', 0.324),
  ('bishamon_dev', 'dojo-edit-distance', 'cur', 0.764),
  ('bishamon_dev', 'dojo-build-order', 'wk', 0.544),
  ('oni_grep', 'demo-mission-reverse', 'm3', 0.5),
  ('oni_grep', 'dojo-rle', 'm2', 0.269),
  ('oni_grep', 'demo-mission-words', 'm2', 0.709),
  ('oni_grep', 'dojo-top-ip', 'm1', 0.258),
  ('oni_grep', 'dojo-roman', 'm1', 0.698),
  ('oni_grep', 'dojo-intervals', 'cur', 0.5),
  ('oni_grep', 'dojo-metro', 'wk', 0.456),
  ('yuki_ops', 'demo-mission-reverse', 'm2', 0.1847),
  ('yuki_ops', 'demo-mission-words', 'm2', 0.478),
  ('yuki_ops', 'dojo-rle', 'm2', 0.7713),
  ('yuki_ops', 'dojo-intervals', 'm1', 0.412),
  ('yuki_ops', 'dojo-top-ip', 'cur', 0.456),
  ('yuki_ops', 'dojo-roman', 'wk', 0.236),
  ('yuki_ops', 'dojo-delivery', 'wk', 0.676),
  ('hana_py', 'dojo-rle', 'm3', 0.236),
  ('hana_py', 'demo-mission-words', 'm3', 0.5293),
  ('hana_py', 'dojo-roman', 'm3', 0.8227),
  ('hana_py', 'demo-mission-reverse', 'm1', 0.544),
  ('hana_py', 'dojo-intervals', 'cur', 0.324),
  ('hana_py', 'dojo-top-ip', 'cur', 0.764),
  ('sora_net', 'demo-mission-reverse', 'm2', 0.357),
  ('sora_net', 'dojo-top-ip', 'm2', 0.797),
  ('sora_net', 'demo-mission-words', 'cur', 0.676),
  ('kage_sh', 'demo-mission-reverse', 'm1', 0.2433),
  ('kage_sh', 'dojo-rle', 'm1', 0.5367),
  ('kage_sh', 'demo-mission-words', 'm1', 0.83),
  ('kage_sh', 'dojo-roman', 'wk', 0.61),
  ('mizu_stack', 'demo-mission-reverse', 'm3', 0.346),
  ('mizu_stack', 'demo-mission-words', 'm1', 0.368),
  ('mizu_stack', 'dojo-intervals', 'm1', 0.808),
  ('tetsu_ci', 'dojo-rle', 'm2', 0.39),
  ('tetsu_ci', 'demo-mission-reverse', 'cur', 0.236),
  ('tetsu_ci', 'demo-mission-words', 'cur', 0.676),
  ('ren_git', 'demo-mission-reverse', 'wk', 0.346),
  ('demo_student', 'demo-mission-reverse', 'm3', 0.456),
  ('demo_student', 'demo-mission-words', 'm2', 0.434),
  ('demo_student', 'dojo-roman', 'm1', 0.236),
  ('demo_student', 'dojo-intervals', 'm1', 0.676),
  ('demo_rival', 'demo-mission-reverse', 'm2', 0.544),
  ('demo_rival', 'dojo-metro', 'm1', 0.291),
  ('demo_rival', 'dojo-edit-distance', 'm1', 0.731),
  ('demo_rival2', 'demo-mission-words', 'm1', 0.5)
;

CREATE TEMP TABLE seed_new_passes (id bigint, user_id bigint, task_id bigint, created_at timestamptz) ON COMMIT DROP;
WITH src AS (
  SELECT u.user_id, t.id AS task_id, s.code, pg_temp.seed_at(p.win, p.f) AS at,
         (SELECT count(*) FROM core.test_cases tc WHERE tc.task_id = t.id) AS tests
  FROM seed_passes p
  JOIN seed_uid u ON u.nick = p.nick
  JOIN core.tasks t ON t.slug = p.slug AND t.course_id IS NULL
  JOIN seed_solutions s ON s.slug = p.slug
  WHERE NOT EXISTS (SELECT 1 FROM core.submissions x
                    WHERE x.user_id = u.user_id AND x.task_id = t.id AND x.status = 'passed' AND NOT x.dry_run)
), ins AS (
  INSERT INTO core.submissions (task_id, user_id, status, code, output, created_at, updated_at, dry_run)
  SELECT task_id, user_id, 'passed', code, 'пройдено ' || tests || ' из ' || tests || ' тест-кейсов', at, at, false
  FROM src ORDER BY at
  RETURNING id, user_id, task_id, created_at
)
INSERT INTO seed_new_passes SELECT id, user_id, task_id, created_at FROM ins;

INSERT INTO core.submission_test_results (submission_id, test_case_id, name, passed, duration_ms, output, position, created_at)
SELECT np.id, tc.id, coalesce(tc.name, 'тест ' || row_number() OVER w), true,
       14 + ((np.id * 7 + tc.id * 13) % 60)::int, NULL, (row_number() OVER w)::smallint, np.created_at
FROM seed_new_passes np
JOIN core.test_cases tc ON tc.task_id = np.task_id
WINDOW w AS (PARTITION BY np.id ORDER BY tc.id)
ORDER BY np.id, tc.id;

-- 4. Рейтинговые дуэли: (n, окно, доля, вызвавший, соперник, победил 1/2, миссия).
CREATE TEMP TABLE seed_duels (n int, win text, f double precision, a text, b text, winner int, slug text) ON COMMIT DROP;
INSERT INTO seed_duels VALUES
  (1, 'm3', 0.029, 'bishamon_dev', 'kuro_hako', 2, 'dojo-edit-distance'),
  (2, 'm3', 0.0375, 'mizu_stack', 'kage_sh', 2, 'demo-mission-reverse'),
  (3, 'm3', 0.0504, 'kage_sh', 'hana_py', 2, 'dojo-roman'),
  (4, 'm3', 0.0554, 'demo_rival', 'sora_net', 2, 'dojo-top-ip'),
  (5, 'm3', 0.0593, 'oni_grep', 'yuki_ops', 1, 'dojo-stream-median'),
  (6, 'm3', 0.0611, 'shinobi_ops', 'taka_no_me', 2, 'dojo-build-order'),
  (7, 'm3', 0.0615, 'taka_no_me', 'shinobi_ops', 1, 'dojo-rack-cables'),
  (8, 'm3', 0.0628, 'shinobi_ops', 'kuro_hako', 2, 'dojo-edit-distance'),
  (9, 'm3', 0.063, 'sora_net', 'demo_rival', 1, 'dojo-delivery'),
  (10, 'm3', 0.0645, 'taka_no_me', 'kuro_hako', 1, 'demo-mission-words'),
  (11, 'm3', 0.0692, 'bishamon_dev', 'oni_grep', 1, 'dojo-roman'),
  (12, 'm3', 0.0731, 'kuro_hako', 'shinobi_ops', 2, 'dojo-metro'),
  (13, 'm3', 0.077, 'bishamon_dev', 'kuro_hako', 2, 'dojo-intervals'),
  (14, 'm3', 0.0791, 'oni_grep', 'kage_sh', 1, 'dojo-build-order'),
  (15, 'm3', 0.0839, 'bishamon_dev', 'taka_no_me', 2, 'dojo-roman'),
  (16, 'm3', 0.0914, 'yuki_ops', 'kuro_hako', 2, 'dojo-delivery'),
  (17, 'm3', 0.1032, 'hana_py', 'yuki_ops', 1, 'dojo-rle'),
  (18, 'm3', 0.1058, 'kuro_hako', 'taka_no_me', 2, 'demo-mission-reverse'),
  (19, 'm3', 0.1092, 'sora_net', 'bishamon_dev', 2, 'dojo-delivery'),
  (20, 'm3', 0.1132, 'demo_rival', 'sora_net', 2, 'dojo-delivery'),
  (21, 'm3', 0.1169, 'bishamon_dev', 'kuro_hako', 2, 'dojo-intervals'),
  (22, 'm3', 0.119, 'kage_sh', 'hana_py', 2, 'demo-mission-reverse'),
  (23, 'm3', 0.1219, 'shinobi_ops', 'oni_grep', 1, 'dojo-build-order'),
  (24, 'm3', 0.1374, 'taka_no_me', 'shinobi_ops', 2, 'dojo-delivery'),
  (25, 'm3', 0.1425, 'taka_no_me', 'shinobi_ops', 1, 'dojo-rle'),
  (26, 'm3', 0.151, 'kage_sh', 'shinobi_ops', 2, 'dojo-intervals'),
  (27, 'm3', 0.156, 'hana_py', 'demo_student', 1, 'dojo-edit-distance'),
  (28, 'm3', 0.1637, 'hana_py', 'yuki_ops', 2, 'dojo-edit-distance'),
  (29, 'm3', 0.1688, 'taka_no_me', 'shinobi_ops', 2, 'demo-mission-words'),
  (30, 'm3', 0.1749, 'mizu_stack', 'yuki_ops', 2, 'dojo-stream-median'),
  (31, 'm3', 0.1819, 'kuro_hako', 'bishamon_dev', 2, 'dojo-edit-distance'),
  (32, 'm3', 0.1828, 'bishamon_dev', 'yuki_ops', 1, 'dojo-intervals'),
  (33, 'm3', 0.1858, 'taka_no_me', 'shinobi_ops', 1, 'dojo-edit-distance'),
  (34, 'm3', 0.1904, 'yuki_ops', 'oni_grep', 2, 'demo-mission-words'),
  (35, 'm3', 0.1907, 'sora_net', 'yuki_ops', 1, 'dojo-stream-median'),
  (36, 'm3', 0.2038, 'mizu_stack', 'sora_net', 2, 'dojo-stream-median'),
  (37, 'm3', 0.2057, 'kuro_hako', 'taka_no_me', 2, 'dojo-edit-distance'),
  (38, 'm3', 0.2078, 'kage_sh', 'mizu_stack', 1, 'dojo-intervals'),
  (39, 'm3', 0.2146, 'kage_sh', 'mizu_stack', 1, 'dojo-build-order'),
  (40, 'm3', 0.2196, 'taka_no_me', 'oni_grep', 1, 'dojo-intervals'),
  (41, 'm3', 0.2197, 'kage_sh', 'mizu_stack', 1, 'dojo-rle'),
  (42, 'm3', 0.2225, 'taka_no_me', 'shinobi_ops', 1, 'dojo-intervals'),
  (43, 'm3', 0.2258, 'mizu_stack', 'kage_sh', 1, 'dojo-delivery'),
  (44, 'm3', 0.2331, 'bishamon_dev', 'yuki_ops', 2, 'dojo-intervals'),
  (45, 'm3', 0.2397, 'shinobi_ops', 'kuro_hako', 1, 'dojo-roman'),
  (46, 'm3', 0.2422, 'oni_grep', 'shinobi_ops', 2, 'dojo-edit-distance'),
  (47, 'm3', 0.2466, 'sora_net', 'hana_py', 1, 'dojo-roman'),
  (48, 'm3', 0.2479, 'hana_py', 'bishamon_dev', 2, 'dojo-edit-distance'),
  (49, 'm3', 0.2522, 'shinobi_ops', 'kuro_hako', 2, 'dojo-roman'),
  (50, 'm3', 0.2527, 'bishamon_dev', 'kuro_hako', 2, 'dojo-top-ip'),
  (51, 'm3', 0.2586, 'bishamon_dev', 'kuro_hako', 1, 'demo-mission-reverse'),
  (52, 'm3', 0.2591, 'taka_no_me', 'shinobi_ops', 1, 'dojo-stream-median'),
  (53, 'm3', 0.2642, 'sora_net', 'mizu_stack', 1, 'dojo-rle'),
  (54, 'm3', 0.2776, 'taka_no_me', 'shinobi_ops', 1, 'dojo-rack-cables'),
  (55, 'm3', 0.2853, 'bishamon_dev', 'taka_no_me', 2, 'dojo-metro'),
  (56, 'm3', 0.2856, 'hana_py', 'yuki_ops', 2, 'demo-mission-words'),
  (57, 'm3', 0.2892, 'kuro_hako', 'bishamon_dev', 2, 'dojo-delivery'),
  (58, 'm3', 0.2974, 'kuro_hako', 'shinobi_ops', 2, 'dojo-intervals'),
  (59, 'm3', 0.2987, 'hana_py', 'demo_rival', 2, 'dojo-roman'),
  (60, 'm3', 0.3017, 'taka_no_me', 'bishamon_dev', 1, 'dojo-rle'),
  (61, 'm3', 0.3082, 'bishamon_dev', 'kuro_hako', 2, 'demo-mission-reverse'),
  (62, 'm3', 0.3129, 'kage_sh', 'oni_grep', 2, 'dojo-rack-cables'),
  (63, 'm3', 0.3175, 'oni_grep', 'yuki_ops', 1, 'dojo-rack-cables'),
  (64, 'm3', 0.3278, 'sora_net', 'yuki_ops', 2, 'dojo-metro'),
  (65, 'm3', 0.3378, 'kuro_hako', 'bishamon_dev', 1, 'dojo-top-ip'),
  (66, 'm3', 0.3381, 'bishamon_dev', 'oni_grep', 2, 'dojo-roman'),
  (67, 'm3', 0.3431, 'yuki_ops', 'shinobi_ops', 2, 'dojo-rack-cables'),
  (68, 'm3', 0.3491, 'bishamon_dev', 'oni_grep', 1, 'dojo-stream-median'),
  (69, 'm3', 0.3616, 'shinobi_ops', 'taka_no_me', 2, 'dojo-intervals'),
  (70, 'm3', 0.3682, 'taka_no_me', 'bishamon_dev', 1, 'dojo-intervals'),
  (71, 'm3', 0.3864, 'taka_no_me', 'shinobi_ops', 1, 'dojo-edit-distance'),
  (72, 'm3', 0.4002, 'kuro_hako', 'oni_grep', 2, 'demo-mission-words'),
  (73, 'm3', 0.4055, 'hana_py', 'bishamon_dev', 2, 'dojo-edit-distance'),
  (74, 'm3', 0.4068, 'sora_net', 'demo_rival', 2, 'dojo-intervals'),
  (75, 'm3', 0.4129, 'taka_no_me', 'shinobi_ops', 1, 'demo-mission-words'),
  (76, 'm3', 0.414, 'oni_grep', 'yuki_ops', 2, 'demo-mission-reverse'),
  (77, 'm3', 0.4142, 'bishamon_dev', 'kuro_hako', 1, 'demo-mission-reverse'),
  (78, 'm3', 0.4163, 'taka_no_me', 'shinobi_ops', 1, 'dojo-rack-cables'),
  (79, 'm3', 0.4174, 'hana_py', 'mizu_stack', 2, 'dojo-rack-cables'),
  (80, 'm3', 0.4244, 'kuro_hako', 'yuki_ops', 1, 'dojo-stream-median'),
  (81, 'm3', 0.427, 'shinobi_ops', 'bishamon_dev', 1, 'demo-mission-words'),
  (82, 'm3', 0.4338, 'sora_net', 'shinobi_ops', 2, 'dojo-rack-cables'),
  (83, 'm3', 0.4464, 'kage_sh', 'hana_py', 2, 'dojo-intervals'),
  (84, 'm3', 0.4607, 'hana_py', 'bishamon_dev', 2, 'dojo-roman'),
  (85, 'm3', 0.4724, 'kuro_hako', 'taka_no_me', 2, 'dojo-metro'),
  (86, 'm3', 0.4746, 'kuro_hako', 'shinobi_ops', 2, 'dojo-delivery'),
  (87, 'm3', 0.4787, 'bishamon_dev', 'kuro_hako', 2, 'dojo-stream-median'),
  (88, 'm3', 0.491, 'taka_no_me', 'kuro_hako', 1, 'demo-mission-words'),
  (89, 'm3', 0.4945, 'yuki_ops', 'oni_grep', 2, 'dojo-rack-cables'),
  (90, 'm3', 0.4986, 'kage_sh', 'yuki_ops', 2, 'dojo-stream-median'),
  (91, 'm3', 0.5057, 'oni_grep', 'bishamon_dev', 2, 'dojo-build-order'),
  (92, 'm3', 0.508, 'oni_grep', 'bishamon_dev', 1, 'dojo-delivery'),
  (93, 'm3', 0.5269, 'taka_no_me', 'bishamon_dev', 1, 'dojo-roman'),
  (94, 'm3', 0.5281, 'taka_no_me', 'shinobi_ops', 1, 'dojo-rack-cables'),
  (95, 'm3', 0.5332, 'bishamon_dev', 'sora_net', 1, 'dojo-rack-cables'),
  (96, 'm3', 0.5352, 'sora_net', 'mizu_stack', 1, 'dojo-stream-median'),
  (97, 'm3', 0.5457, 'kage_sh', 'demo_rival', 1, 'dojo-intervals'),
  (98, 'm3', 0.5562, 'sora_net', 'oni_grep', 2, 'dojo-rle'),
  (99, 'm3', 0.5627, 'hana_py', 'kage_sh', 2, 'dojo-rle'),
  (100, 'm3', 0.5695, 'shinobi_ops', 'yuki_ops', 1, 'dojo-roman'),
  (101, 'm3', 0.595, 'sora_net', 'mizu_stack', 2, 'demo-mission-words'),
  (102, 'm3', 0.6016, 'taka_no_me', 'shinobi_ops', 1, 'dojo-edit-distance'),
  (103, 'm3', 0.6108, 'oni_grep', 'kuro_hako', 2, 'dojo-rack-cables'),
  (104, 'm3', 0.6157, 'mizu_stack', 'demo_rival', 2, 'dojo-rle'),
  (105, 'm3', 0.6213, 'hana_py', 'kage_sh', 1, 'dojo-edit-distance'),
  (106, 'm3', 0.6219, 'taka_no_me', 'shinobi_ops', 1, 'dojo-metro'),
  (107, 'm3', 0.6274, 'kuro_hako', 'shinobi_ops', 2, 'dojo-top-ip'),
  (108, 'm3', 0.6368, 'yuki_ops', 'hana_py', 1, 'demo-mission-reverse'),
  (109, 'm3', 0.6478, 'bishamon_dev', 'kuro_hako', 2, 'dojo-rack-cables'),
  (110, 'm3', 0.6485, 'kuro_hako', 'oni_grep', 2, 'dojo-roman'),
  (111, 'm3', 0.6506, 'taka_no_me', 'shinobi_ops', 1, 'dojo-metro'),
  (112, 'm3', 0.6605, 'shinobi_ops', 'kuro_hako', 1, 'dojo-rack-cables'),
  (113, 'm3', 0.6616, 'hana_py', 'bishamon_dev', 2, 'dojo-rack-cables'),
  (114, 'm3', 0.6648, 'sora_net', 'hana_py', 1, 'dojo-edit-distance'),
  (115, 'm3', 0.6698, 'oni_grep', 'yuki_ops', 1, 'dojo-stream-median'),
  (116, 'm3', 0.6785, 'oni_grep', 'bishamon_dev', 2, 'dojo-edit-distance'),
  (117, 'm3', 0.6894, 'kuro_hako', 'bishamon_dev', 1, 'dojo-metro'),
  (118, 'm3', 0.7226, 'mizu_stack', 'sora_net', 1, 'demo-mission-reverse'),
  (119, 'm3', 0.7255, 'hana_py', 'sora_net', 1, 'dojo-rack-cables'),
  (120, 'm3', 0.7349, 'kuro_hako', 'shinobi_ops', 1, 'dojo-intervals'),
  (121, 'm3', 0.7371, 'yuki_ops', 'shinobi_ops', 2, 'dojo-edit-distance'),
  (122, 'm3', 0.7546, 'yuki_ops', 'hana_py', 1, 'dojo-delivery'),
  (123, 'm3', 0.7546, 'bishamon_dev', 'kuro_hako', 2, 'dojo-top-ip'),
  (124, 'm3', 0.7628, 'oni_grep', 'yuki_ops', 1, 'dojo-stream-median'),
  (125, 'm3', 0.7642, 'shinobi_ops', 'yuki_ops', 1, 'dojo-rack-cables'),
  (126, 'm3', 0.7724, 'hana_py', 'yuki_ops', 2, 'dojo-intervals'),
  (127, 'm3', 0.7792, 'taka_no_me', 'bishamon_dev', 1, 'dojo-edit-distance'),
  (128, 'm3', 0.7875, 'hana_py', 'kage_sh', 1, 'dojo-roman'),
  (129, 'm3', 0.7884, 'mizu_stack', 'sora_net', 2, 'dojo-build-order'),
  (130, 'm3', 0.7884, 'sora_net', 'kage_sh', 2, 'demo-mission-reverse'),
  (131, 'm3', 0.7944, 'taka_no_me', 'kuro_hako', 1, 'demo-mission-reverse'),
  (132, 'm3', 0.8001, 'kuro_hako', 'shinobi_ops', 2, 'dojo-intervals'),
  (133, 'm3', 0.8022, 'bishamon_dev', 'oni_grep', 1, 'dojo-metro'),
  (134, 'm3', 0.8052, 'taka_no_me', 'bishamon_dev', 1, 'dojo-stream-median'),
  (135, 'm3', 0.8158, 'yuki_ops', 'oni_grep', 1, 'dojo-rack-cables'),
  (136, 'm3', 0.8178, 'yuki_ops', 'taka_no_me', 2, 'demo-mission-reverse'),
  (137, 'm3', 0.8341, 'yuki_ops', 'mizu_stack', 1, 'demo-mission-words'),
  (138, 'm3', 0.8405, 'bishamon_dev', 'oni_grep', 1, 'dojo-stream-median'),
  (139, 'm3', 0.8509, 'hana_py', 'sora_net', 1, 'demo-mission-reverse'),
  (140, 'm3', 0.8549, 'bishamon_dev', 'oni_grep', 1, 'demo-mission-words'),
  (141, 'm3', 0.8589, 'yuki_ops', 'mizu_stack', 1, 'dojo-stream-median'),
  (142, 'm3', 0.8648, 'kage_sh', 'oni_grep', 2, 'dojo-stream-median'),
  (143, 'm3', 0.867, 'shinobi_ops', 'oni_grep', 1, 'demo-mission-reverse'),
  (144, 'm3', 0.8737, 'sora_net', 'kage_sh', 1, 'dojo-roman'),
  (145, 'm3', 0.8801, 'shinobi_ops', 'taka_no_me', 2, 'dojo-intervals'),
  (146, 'm3', 0.883, 'oni_grep', 'bishamon_dev', 2, 'dojo-rle'),
  (147, 'm3', 0.8838, 'yuki_ops', 'taka_no_me', 2, 'demo-mission-reverse'),
  (148, 'm3', 0.8849, 'oni_grep', 'kuro_hako', 2, 'dojo-edit-distance'),
  (149, 'm3', 0.8881, 'shinobi_ops', 'taka_no_me', 2, 'dojo-build-order'),
  (150, 'm3', 0.8925, 'yuki_ops', 'hana_py', 1, 'dojo-roman'),
  (151, 'm3', 0.9012, 'taka_no_me', 'shinobi_ops', 1, 'dojo-edit-distance'),
  (152, 'm3', 0.9059, 'kuro_hako', 'hana_py', 1, 'dojo-intervals'),
  (153, 'm3', 0.9076, 'bishamon_dev', 'kuro_hako', 2, 'dojo-stream-median'),
  (154, 'm3', 0.9104, 'taka_no_me', 'kuro_hako', 1, 'dojo-roman'),
  (155, 'm3', 0.9109, 'bishamon_dev', 'hana_py', 1, 'demo-mission-reverse'),
  (156, 'm3', 0.9172, 'taka_no_me', 'shinobi_ops', 1, 'dojo-top-ip'),
  (157, 'm3', 0.9256, 'kuro_hako', 'shinobi_ops', 2, 'dojo-stream-median'),
  (158, 'm3', 0.9365, 'mizu_stack', 'sora_net', 2, 'demo-mission-words'),
  (159, 'm3', 0.938, 'kuro_hako', 'bishamon_dev', 1, 'dojo-metro'),
  (160, 'm3', 0.9415, 'bishamon_dev', 'yuki_ops', 1, 'dojo-rack-cables'),
  (161, 'm3', 0.9433, 'bishamon_dev', 'kuro_hako', 2, 'dojo-delivery'),
  (162, 'm3', 0.9433, 'kuro_hako', 'shinobi_ops', 1, 'dojo-intervals'),
  (163, 'm3', 0.9474, 'bishamon_dev', 'kuro_hako', 1, 'dojo-intervals'),
  (164, 'm3', 0.9498, 'yuki_ops', 'kage_sh', 1, 'dojo-metro'),
  (165, 'm3', 0.9522, 'hana_py', 'oni_grep', 2, 'demo-mission-reverse'),
  (166, 'm3', 0.9625, 'bishamon_dev', 'kuro_hako', 1, 'dojo-build-order'),
  (167, 'm3', 0.9682, 'sora_net', 'mizu_stack', 2, 'dojo-intervals'),
  (168, 'm3', 0.9709, 'mizu_stack', 'kage_sh', 2, 'dojo-rack-cables'),
  (169, 'm3', 0.9774, 'bishamon_dev', 'yuki_ops', 1, 'dojo-delivery'),
  (170, 'm3', 0.9777, 'taka_no_me', 'shinobi_ops', 1, 'dojo-rack-cables'),
  (171, 'm2', 0.022, 'shinobi_ops', 'oni_grep', 1, 'dojo-build-order'),
  (172, 'm2', 0.0268, 'bishamon_dev', 'kuro_hako', 2, 'dojo-edit-distance'),
  (173, 'm2', 0.0499, 'kuro_hako', 'bishamon_dev', 1, 'dojo-rle'),
  (174, 'm2', 0.0506, 'sora_net', 'kage_sh', 1, 'dojo-top-ip'),
  (175, 'm2', 0.0532, 'shinobi_ops', 'kuro_hako', 1, 'dojo-build-order'),
  (176, 'm2', 0.0543, 'sora_net', 'kage_sh', 1, 'dojo-intervals'),
  (177, 'm2', 0.0686, 'mizu_stack', 'tetsu_ci', 1, 'dojo-stream-median'),
  (178, 'm2', 0.0744, 'shinobi_ops', 'taka_no_me', 2, 'dojo-rack-cables'),
  (179, 'm2', 0.0753, 'taka_no_me', 'bishamon_dev', 1, 'dojo-roman'),
  (180, 'm2', 0.0861, 'taka_no_me', 'yuki_ops', 1, 'dojo-intervals'),
  (181, 'm2', 0.0889, 'bishamon_dev', 'shinobi_ops', 2, 'dojo-intervals'),
  (182, 'm2', 0.095, 'kage_sh', 'mizu_stack', 1, 'demo-mission-reverse'),
  (183, 'm2', 0.1015, 'mizu_stack', 'hana_py', 2, 'dojo-roman'),
  (184, 'm2', 0.1179, 'taka_no_me', 'shinobi_ops', 2, 'dojo-build-order'),
  (185, 'm2', 0.1267, 'oni_grep', 'hana_py', 1, 'dojo-rle'),
  (186, 'm2', 0.132, 'hana_py', 'sora_net', 1, 'dojo-rle'),
  (187, 'm2', 0.1345, 'bishamon_dev', 'oni_grep', 2, 'demo-mission-reverse'),
  (188, 'm2', 0.1388, 'tetsu_ci', 'mizu_stack', 2, 'dojo-top-ip'),
  (189, 'm2', 0.144, 'yuki_ops', 'bishamon_dev', 2, 'dojo-build-order'),
  (190, 'm2', 0.1465, 'hana_py', 'yuki_ops', 2, 'demo-mission-words'),
  (191, 'm2', 0.1471, 'hana_py', 'oni_grep', 2, 'dojo-roman'),
  (192, 'm2', 0.1504, 'shinobi_ops', 'taka_no_me', 2, 'demo-mission-words'),
  (193, 'm2', 0.161, 'shinobi_ops', 'kuro_hako', 1, 'dojo-rack-cables'),
  (194, 'm2', 0.1667, 'tetsu_ci', 'mizu_stack', 2, 'dojo-intervals'),
  (195, 'm2', 0.1675, 'kage_sh', 'mizu_stack', 1, 'dojo-edit-distance'),
  (196, 'm2', 0.1755, 'shinobi_ops', 'kuro_hako', 1, 'demo-mission-words'),
  (197, 'm2', 0.1767, 'kage_sh', 'hana_py', 2, 'dojo-edit-distance'),
  (198, 'm2', 0.177, 'kuro_hako', 'taka_no_me', 2, 'dojo-metro'),
  (199, 'm2', 0.1813, 'mizu_stack', 'oni_grep', 2, 'dojo-edit-distance'),
  (200, 'm2', 0.184, 'tetsu_ci', 'kage_sh', 2, 'dojo-delivery'),
  (201, 'm2', 0.1965, 'hana_py', 'yuki_ops', 2, 'dojo-stream-median'),
  (202, 'm2', 0.2005, 'shinobi_ops', 'kuro_hako', 1, 'dojo-stream-median'),
  (203, 'm2', 0.2012, 'taka_no_me', 'shinobi_ops', 1, 'dojo-stream-median'),
  (204, 'm2', 0.2029, 'sora_net', 'kage_sh', 2, 'dojo-roman'),
  (205, 'm2', 0.2084, 'oni_grep', 'tetsu_ci', 1, 'dojo-intervals'),
  (206, 'm2', 0.2089, 'taka_no_me', 'shinobi_ops', 1, 'dojo-intervals'),
  (207, 'm2', 0.2092, 'hana_py', 'kage_sh', 1, 'demo-mission-words'),
  (208, 'm2', 0.2383, 'yuki_ops', 'sora_net', 1, 'dojo-build-order'),
  (209, 'm2', 0.2414, 'kuro_hako', 'oni_grep', 1, 'dojo-rack-cables'),
  (210, 'm2', 0.2421, 'mizu_stack', 'tetsu_ci', 2, 'dojo-intervals'),
  (211, 'm2', 0.2433, 'taka_no_me', 'shinobi_ops', 1, 'dojo-top-ip'),
  (212, 'm2', 0.2531, 'kage_sh', 'hana_py', 2, 'dojo-rle'),
  (213, 'm2', 0.255, 'bishamon_dev', 'yuki_ops', 1, 'dojo-intervals'),
  (214, 'm2', 0.26, 'mizu_stack', 'kage_sh', 2, 'demo-mission-words'),
  (215, 'm2', 0.2653, 'shinobi_ops', 'bishamon_dev', 1, 'dojo-rack-cables'),
  (216, 'm2', 0.2654, 'kuro_hako', 'hana_py', 1, 'dojo-delivery'),
  (217, 'm2', 0.2734, 'demo_student', 'tetsu_ci', 1, 'dojo-delivery'),
  (218, 'm2', 0.274, 'shinobi_ops', 'kuro_hako', 1, 'dojo-stream-median'),
  (219, 'm2', 0.2746, 'kuro_hako', 'taka_no_me', 2, 'dojo-delivery'),
  (220, 'm2', 0.2766, 'yuki_ops', 'kuro_hako', 2, 'dojo-rack-cables'),
  (221, 'm2', 0.2811, 'sora_net', 'kage_sh', 2, 'dojo-top-ip'),
  (222, 'm2', 0.2816, 'sora_net', 'yuki_ops', 1, 'dojo-metro'),
  (223, 'm2', 0.3227, 'hana_py', 'bishamon_dev', 2, 'dojo-delivery'),
  (224, 'm2', 0.3298, 'taka_no_me', 'shinobi_ops', 1, 'dojo-delivery'),
  (225, 'm2', 0.3339, 'sora_net', 'yuki_ops', 2, 'dojo-rack-cables'),
  (226, 'm2', 0.3349, 'taka_no_me', 'shinobi_ops', 1, 'dojo-delivery'),
  (227, 'm2', 0.3388, 'yuki_ops', 'hana_py', 1, 'dojo-roman'),
  (228, 'm2', 0.3398, 'taka_no_me', 'kuro_hako', 1, 'demo-mission-words'),
  (229, 'm2', 0.3464, 'oni_grep', 'sora_net', 1, 'demo-mission-reverse'),
  (230, 'm2', 0.3633, 'hana_py', 'kage_sh', 2, 'demo-mission-words'),
  (231, 'm2', 0.368, 'hana_py', 'kuro_hako', 2, 'demo-mission-reverse'),
  (232, 'm2', 0.3698, 'sora_net', 'kage_sh', 2, 'dojo-build-order'),
  (233, 'm2', 0.3721, 'oni_grep', 'taka_no_me', 2, 'dojo-intervals'),
  (234, 'm2', 0.3734, 'yuki_ops', 'oni_grep', 2, 'dojo-stream-median'),
  (235, 'm2', 0.3801, 'kuro_hako', 'oni_grep', 1, 'dojo-build-order'),
  (236, 'm2', 0.3897, 'sora_net', 'oni_grep', 2, 'dojo-intervals'),
  (237, 'm2', 0.4029, 'bishamon_dev', 'kuro_hako', 2, 'dojo-rack-cables'),
  (238, 'm2', 0.4096, 'oni_grep', 'yuki_ops', 1, 'dojo-stream-median'),
  (239, 'm2', 0.4307, 'bishamon_dev', 'mizu_stack', 1, 'dojo-delivery'),
  (240, 'm2', 0.4325, 'tetsu_ci', 'mizu_stack', 2, 'demo-mission-reverse'),
  (241, 'm2', 0.4338, 'oni_grep', 'sora_net', 1, 'dojo-metro'),
  (242, 'm2', 0.4354, 'shinobi_ops', 'yuki_ops', 1, 'dojo-build-order'),
  (243, 'm2', 0.4375, 'sora_net', 'hana_py', 2, 'dojo-top-ip'),
  (244, 'm2', 0.4411, 'oni_grep', 'yuki_ops', 1, 'dojo-top-ip'),
  (245, 'm2', 0.4421, 'taka_no_me', 'kuro_hako', 1, 'dojo-rack-cables'),
  (246, 'm2', 0.4436, 'shinobi_ops', 'bishamon_dev', 1, 'dojo-stream-median'),
  (247, 'm2', 0.4482, 'sora_net', 'mizu_stack', 1, 'demo-mission-words'),
  (248, 'm2', 0.4513, 'taka_no_me', 'shinobi_ops', 1, 'demo-mission-words'),
  (249, 'm2', 0.4611, 'kage_sh', 'hana_py', 2, 'dojo-rle'),
  (250, 'm2', 0.4611, 'taka_no_me', 'kuro_hako', 1, 'dojo-rle'),
  (251, 'm2', 0.4731, 'taka_no_me', 'kuro_hako', 1, 'dojo-edit-distance'),
  (252, 'm2', 0.4742, 'sora_net', 'taka_no_me', 2, 'demo-mission-words'),
  (253, 'm2', 0.4781, 'mizu_stack', 'yuki_ops', 2, 'dojo-delivery'),
  (254, 'm2', 0.4848, 'tetsu_ci', 'mizu_stack', 2, 'demo-mission-words'),
  (255, 'm2', 0.4905, 'mizu_stack', 'oni_grep', 2, 'dojo-delivery'),
  (256, 'm2', 0.491, 'oni_grep', 'yuki_ops', 1, 'dojo-intervals'),
  (257, 'm2', 0.4948, 'yuki_ops', 'hana_py', 2, 'dojo-top-ip'),
  (258, 'm2', 0.5011, 'taka_no_me', 'kuro_hako', 1, 'dojo-metro'),
  (259, 'm2', 0.5052, 'hana_py', 'oni_grep', 2, 'dojo-roman'),
  (260, 'm2', 0.5124, 'kage_sh', 'tetsu_ci', 1, 'dojo-rle'),
  (261, 'm2', 0.5128, 'shinobi_ops', 'kuro_hako', 2, 'demo-mission-reverse'),
  (262, 'm2', 0.5128, 'shinobi_ops', 'kuro_hako', 1, 'dojo-metro'),
  (263, 'm2', 0.5172, 'oni_grep', 'bishamon_dev', 2, 'dojo-top-ip'),
  (264, 'm2', 0.5192, 'taka_no_me', 'shinobi_ops', 2, 'demo-mission-words'),
  (265, 'm2', 0.5269, 'hana_py', 'kage_sh', 2, 'demo-mission-words'),
  (266, 'm2', 0.5304, 'oni_grep', 'yuki_ops', 1, 'dojo-rle'),
  (267, 'm2', 0.5316, 'yuki_ops', 'oni_grep', 1, 'dojo-rack-cables'),
  (268, 'm2', 0.5332, 'sora_net', 'kage_sh', 2, 'demo-mission-reverse'),
  (269, 'm2', 0.534, 'kuro_hako', 'sora_net', 1, 'dojo-metro'),
  (270, 'm2', 0.5346, 'kuro_hako', 'oni_grep', 2, 'dojo-roman'),
  (271, 'm2', 0.5369, 'hana_py', 'yuki_ops', 1, 'dojo-roman'),
  (272, 'm2', 0.5396, 'mizu_stack', 'tetsu_ci', 1, 'dojo-rle'),
  (273, 'm2', 0.5426, 'kuro_hako', 'bishamon_dev', 1, 'dojo-rack-cables'),
  (274, 'm2', 0.5598, 'tetsu_ci', 'mizu_stack', 2, 'demo-mission-reverse'),
  (275, 'm2', 0.5679, 'taka_no_me', 'shinobi_ops', 1, 'dojo-delivery'),
  (276, 'm2', 0.5692, 'yuki_ops', 'hana_py', 2, 'dojo-rack-cables'),
  (277, 'm2', 0.5751, 'yuki_ops', 'hana_py', 1, 'dojo-build-order'),
  (278, 'm2', 0.5883, 'kuro_hako', 'oni_grep', 1, 'dojo-stream-median'),
  (279, 'm2', 0.5957, 'shinobi_ops', 'taka_no_me', 1, 'dojo-rle'),
  (280, 'm2', 0.5971, 'bishamon_dev', 'oni_grep', 1, 'dojo-rle'),
  (281, 'm2', 0.6052, 'shinobi_ops', 'kuro_hako', 1, 'dojo-build-order'),
  (282, 'm2', 0.6096, 'shinobi_ops', 'kage_sh', 1, 'demo-mission-words'),
  (283, 'm2', 0.612, 'hana_py', 'kage_sh', 1, 'dojo-rack-cables'),
  (284, 'm2', 0.6169, 'kuro_hako', 'bishamon_dev', 1, 'dojo-rack-cables'),
  (285, 'm2', 0.6253, 'oni_grep', 'bishamon_dev', 2, 'demo-mission-words'),
  (286, 'm2', 0.6412, 'hana_py', 'kage_sh', 2, 'demo-mission-words'),
  (287, 'm2', 0.6537, 'sora_net', 'hana_py', 2, 'dojo-metro'),
  (288, 'm2', 0.6552, 'bishamon_dev', 'shinobi_ops', 2, 'dojo-rle'),
  (289, 'm2', 0.6595, 'sora_net', 'kage_sh', 1, 'dojo-edit-distance'),
  (290, 'm2', 0.6613, 'oni_grep', 'hana_py', 1, 'dojo-build-order'),
  (291, 'm2', 0.6674, 'hana_py', 'yuki_ops', 2, 'dojo-stream-median'),
  (292, 'm2', 0.6767, 'tetsu_ci', 'mizu_stack', 2, 'dojo-roman'),
  (293, 'm2', 0.6789, 'kuro_hako', 'shinobi_ops', 2, 'dojo-rle'),
  (294, 'm2', 0.682, 'demo_student', 'sora_net', 2, 'dojo-intervals'),
  (295, 'm2', 0.6865, 'kage_sh', 'oni_grep', 2, 'dojo-delivery'),
  (296, 'm2', 0.69, 'hana_py', 'oni_grep', 2, 'dojo-stream-median'),
  (297, 'm2', 0.6913, 'hana_py', 'oni_grep', 2, 'dojo-metro'),
  (298, 'm2', 0.6928, 'tetsu_ci', 'mizu_stack', 1, 'dojo-rle'),
  (299, 'm2', 0.6965, 'oni_grep', 'yuki_ops', 2, 'dojo-rle'),
  (300, 'm2', 0.7013, 'sora_net', 'hana_py', 2, 'dojo-metro'),
  (301, 'm2', 0.7035, 'taka_no_me', 'kuro_hako', 1, 'demo-mission-words'),
  (302, 'm2', 0.7085, 'bishamon_dev', 'oni_grep', 1, 'demo-mission-reverse'),
  (303, 'm2', 0.7142, 'bishamon_dev', 'kuro_hako', 2, 'dojo-stream-median'),
  (304, 'm2', 0.7234, 'shinobi_ops', 'kuro_hako', 2, 'dojo-rack-cables'),
  (305, 'm2', 0.7235, 'hana_py', 'sora_net', 1, 'dojo-rle'),
  (306, 'm2', 0.7239, 'sora_net', 'oni_grep', 2, 'dojo-stream-median'),
  (307, 'm2', 0.7266, 'kuro_hako', 'bishamon_dev', 2, 'dojo-edit-distance'),
  (308, 'm2', 0.7271, 'sora_net', 'kage_sh', 1, 'dojo-metro'),
  (309, 'm2', 0.7334, 'shinobi_ops', 'taka_no_me', 2, 'dojo-rle'),
  (310, 'm2', 0.7334, 'sora_net', 'hana_py', 2, 'dojo-intervals'),
  (311, 'm2', 0.7382, 'shinobi_ops', 'sora_net', 1, 'demo-mission-reverse'),
  (312, 'm2', 0.7394, 'oni_grep', 'yuki_ops', 1, 'dojo-rack-cables'),
  (313, 'm2', 0.7439, 'tetsu_ci', 'mizu_stack', 2, 'dojo-top-ip'),
  (314, 'm2', 0.7481, 'taka_no_me', 'shinobi_ops', 2, 'dojo-metro'),
  (315, 'm2', 0.7495, 'oni_grep', 'shinobi_ops', 2, 'demo-mission-reverse'),
  (316, 'm2', 0.7502, 'tetsu_ci', 'mizu_stack', 1, 'demo-mission-words'),
  (317, 'm2', 0.7642, 'shinobi_ops', 'kuro_hako', 1, 'dojo-build-order'),
  (318, 'm2', 0.7644, 'shinobi_ops', 'kuro_hako', 1, 'dojo-roman'),
  (319, 'm2', 0.7656, 'mizu_stack', 'tetsu_ci', 1, 'dojo-top-ip'),
  (320, 'm2', 0.7685, 'hana_py', 'bishamon_dev', 2, 'dojo-intervals'),
  (321, 'm2', 0.7742, 'shinobi_ops', 'kuro_hako', 1, 'demo-mission-words'),
  (322, 'm2', 0.7825, 'kuro_hako', 'bishamon_dev', 1, 'demo-mission-reverse'),
  (323, 'm2', 0.7854, 'shinobi_ops', 'taka_no_me', 2, 'dojo-edit-distance'),
  (324, 'm2', 0.7949, 'shinobi_ops', 'kuro_hako', 1, 'dojo-top-ip'),
  (325, 'm2', 0.7963, 'kuro_hako', 'shinobi_ops', 1, 'dojo-rle'),
  (326, 'm2', 0.7989, 'taka_no_me', 'kuro_hako', 1, 'dojo-metro'),
  (327, 'm2', 0.8011, 'kuro_hako', 'bishamon_dev', 1, 'dojo-build-order'),
  (328, 'm2', 0.8019, 'kage_sh', 'hana_py', 2, 'dojo-stream-median'),
  (329, 'm2', 0.8066, 'bishamon_dev', 'shinobi_ops', 2, 'dojo-intervals'),
  (330, 'm2', 0.8257, 'bishamon_dev', 'oni_grep', 2, 'demo-mission-reverse'),
  (331, 'm2', 0.8321, 'taka_no_me', 'bishamon_dev', 1, 'dojo-rle'),
  (332, 'm2', 0.8355, 'sora_net', 'hana_py', 1, 'dojo-rle'),
  (333, 'm2', 0.8395, 'shinobi_ops', 'kuro_hako', 2, 'dojo-rle'),
  (334, 'm2', 0.8411, 'oni_grep', 'kage_sh', 1, 'dojo-rack-cables'),
  (335, 'm2', 0.8411, 'sora_net', 'mizu_stack', 2, 'dojo-roman'),
  (336, 'm2', 0.867, 'kuro_hako', 'shinobi_ops', 2, 'dojo-rack-cables'),
  (337, 'm2', 0.8675, 'taka_no_me', 'shinobi_ops', 1, 'demo-mission-reverse'),
  (338, 'm2', 0.8851, 'oni_grep', 'hana_py', 1, 'dojo-top-ip'),
  (339, 'm2', 0.8896, 'bishamon_dev', 'yuki_ops', 1, 'dojo-edit-distance'),
  (340, 'm2', 0.8991, 'bishamon_dev', 'yuki_ops', 1, 'dojo-build-order'),
  (341, 'm2', 0.9003, 'shinobi_ops', 'kuro_hako', 1, 'demo-mission-reverse'),
  (342, 'm2', 0.9068, 'yuki_ops', 'hana_py', 1, 'dojo-stream-median'),
  (343, 'm2', 0.9085, 'tetsu_ci', 'mizu_stack', 2, 'dojo-edit-distance'),
  (344, 'm2', 0.915, 'oni_grep', 'kuro_hako', 2, 'dojo-top-ip'),
  (345, 'm2', 0.915, 'kage_sh', 'hana_py', 2, 'dojo-build-order'),
  (346, 'm2', 0.9241, 'hana_py', 'sora_net', 1, 'demo-mission-words'),
  (347, 'm2', 0.9244, 'kuro_hako', 'taka_no_me', 2, 'dojo-intervals'),
  (348, 'm2', 0.9245, 'oni_grep', 'sora_net', 1, 'dojo-stream-median'),
  (349, 'm2', 0.9282, 'sora_net', 'yuki_ops', 2, 'dojo-roman'),
  (350, 'm2', 0.9285, 'bishamon_dev', 'oni_grep', 1, 'dojo-top-ip'),
  (351, 'm2', 0.9294, 'shinobi_ops', 'kuro_hako', 1, 'dojo-stream-median'),
  (352, 'm2', 0.9304, 'hana_py', 'kuro_hako', 2, 'dojo-metro'),
  (353, 'm2', 0.9331, 'hana_py', 'mizu_stack', 1, 'dojo-rle'),
  (354, 'm2', 0.937, 'tetsu_ci', 'sora_net', 2, 'dojo-edit-distance'),
  (355, 'm2', 0.9501, 'yuki_ops', 'oni_grep', 2, 'dojo-stream-median'),
  (356, 'm2', 0.9551, 'kage_sh', 'mizu_stack', 1, 'dojo-delivery'),
  (357, 'm2', 0.956, 'mizu_stack', 'hana_py', 2, 'demo-mission-reverse'),
  (358, 'm2', 0.9592, 'hana_py', 'tetsu_ci', 1, 'dojo-edit-distance'),
  (359, 'm2', 0.9688, 'taka_no_me', 'shinobi_ops', 1, 'dojo-stream-median'),
  (360, 'm2', 0.97, 'oni_grep', 'sora_net', 1, 'dojo-build-order'),
  (361, 'm1', 0.0208, 'kage_sh', 'yuki_ops', 2, 'demo-mission-reverse'),
  (362, 'm1', 0.0376, 'hana_py', 'sora_net', 2, 'dojo-intervals'),
  (363, 'm1', 0.0391, 'shinobi_ops', 'oni_grep', 1, 'dojo-intervals'),
  (364, 'm1', 0.0401, 'hana_py', 'sora_net', 1, 'dojo-rack-cables'),
  (365, 'm1', 0.0568, 'shinobi_ops', 'oni_grep', 1, 'dojo-edit-distance'),
  (366, 'm1', 0.0625, 'oni_grep', 'kage_sh', 1, 'dojo-stream-median'),
  (367, 'm1', 0.0684, 'yuki_ops', 'oni_grep', 2, 'demo-mission-words'),
  (368, 'm1', 0.0698, 'bishamon_dev', 'kuro_hako', 2, 'dojo-intervals'),
  (369, 'm1', 0.0706, 'taka_no_me', 'shinobi_ops', 1, 'dojo-stream-median'),
  (370, 'm1', 0.0787, 'sora_net', 'kage_sh', 1, 'dojo-rle'),
  (371, 'm1', 0.0825, 'sora_net', 'hana_py', 2, 'dojo-delivery'),
  (372, 'm1', 0.0842, 'shinobi_ops', 'taka_no_me', 2, 'demo-mission-words'),
  (373, 'm1', 0.0909, 'shinobi_ops', 'kuro_hako', 2, 'dojo-roman'),
  (374, 'm1', 0.0919, 'bishamon_dev', 'kuro_hako', 2, 'dojo-build-order'),
  (375, 'm1', 0.0922, 'bishamon_dev', 'kuro_hako', 1, 'demo-mission-reverse'),
  (376, 'm1', 0.0923, 'taka_no_me', 'shinobi_ops', 1, 'dojo-stream-median'),
  (377, 'm1', 0.0928, 'shinobi_ops', 'taka_no_me', 1, 'demo-mission-reverse'),
  (378, 'm1', 0.0953, 'taka_no_me', 'kuro_hako', 1, 'dojo-rle'),
  (379, 'm1', 0.1058, 'taka_no_me', 'bishamon_dev', 1, 'dojo-edit-distance'),
  (380, 'm1', 0.107, 'kage_sh', 'sora_net', 2, 'dojo-rle'),
  (381, 'm1', 0.1157, 'oni_grep', 'yuki_ops', 2, 'dojo-edit-distance'),
  (382, 'm1', 0.1209, 'taka_no_me', 'shinobi_ops', 1, 'dojo-intervals'),
  (383, 'm1', 0.1297, 'kuro_hako', 'bishamon_dev', 2, 'dojo-rack-cables'),
  (384, 'm1', 0.133, 'taka_no_me', 'bishamon_dev', 1, 'demo-mission-words'),
  (385, 'm1', 0.1393, 'kuro_hako', 'bishamon_dev', 1, 'dojo-stream-median'),
  (386, 'm1', 0.1421, 'mizu_stack', 'tetsu_ci', 1, 'dojo-stream-median'),
  (387, 'm1', 0.1442, 'sora_net', 'kage_sh', 1, 'dojo-roman'),
  (388, 'm1', 0.1517, 'kage_sh', 'sora_net', 2, 'dojo-intervals'),
  (389, 'm1', 0.153, 'mizu_stack', 'tetsu_ci', 1, 'dojo-intervals'),
  (390, 'm1', 0.1532, 'tetsu_ci', 'mizu_stack', 2, 'dojo-rack-cables'),
  (391, 'm1', 0.1572, 'yuki_ops', 'sora_net', 1, 'dojo-top-ip'),
  (392, 'm1', 0.1664, 'tetsu_ci', 'mizu_stack', 1, 'dojo-rle'),
  (393, 'm1', 0.1674, 'kage_sh', 'demo_rival', 1, 'dojo-rack-cables'),
  (394, 'm1', 0.1722, 'demo_rival', 'kage_sh', 1, 'dojo-build-order'),
  (395, 'm1', 0.1799, 'yuki_ops', 'sora_net', 1, 'dojo-roman'),
  (396, 'm1', 0.1818, 'taka_no_me', 'oni_grep', 1, 'dojo-rack-cables'),
  (397, 'm1', 0.1895, 'oni_grep', 'sora_net', 1, 'demo-mission-reverse'),
  (398, 'm1', 0.1922, 'kage_sh', 'sora_net', 1, 'demo-mission-reverse'),
  (399, 'm1', 0.1935, 'oni_grep', 'yuki_ops', 1, 'dojo-build-order'),
  (400, 'm1', 0.1942, 'tetsu_ci', 'kage_sh', 2, 'dojo-roman'),
  (401, 'm1', 0.1957, 'yuki_ops', 'hana_py', 1, 'dojo-build-order'),
  (402, 'm1', 0.2015, 'kage_sh', 'demo_student', 2, 'dojo-rack-cables'),
  (403, 'm1', 0.2019, 'bishamon_dev', 'oni_grep', 1, 'dojo-top-ip'),
  (404, 'm1', 0.2031, 'shinobi_ops', 'kuro_hako', 1, 'dojo-intervals'),
  (405, 'm1', 0.2129, 'taka_no_me', 'shinobi_ops', 1, 'dojo-rack-cables'),
  (406, 'm1', 0.2238, 'bishamon_dev', 'shinobi_ops', 2, 'dojo-intervals'),
  (407, 'm1', 0.2285, 'hana_py', 'kage_sh', 1, 'dojo-metro'),
  (408, 'm1', 0.2288, 'oni_grep', 'kuro_hako', 2, 'dojo-top-ip'),
  (409, 'm1', 0.2305, 'hana_py', 'bishamon_dev', 2, 'demo-mission-words'),
  (410, 'm1', 0.2312, 'mizu_stack', 'tetsu_ci', 1, 'dojo-intervals'),
  (411, 'm1', 0.2332, 'kuro_hako', 'taka_no_me', 2, 'dojo-stream-median'),
  (412, 'm1', 0.2341, 'tetsu_ci', 'hana_py', 2, 'dojo-stream-median'),
  (413, 'm1', 0.2402, 'shinobi_ops', 'bishamon_dev', 1, 'dojo-rle'),
  (414, 'm1', 0.244, 'taka_no_me', 'shinobi_ops', 1, 'dojo-top-ip'),
  (415, 'm1', 0.2513, 'taka_no_me', 'kuro_hako', 1, 'dojo-rack-cables'),
  (416, 'm1', 0.2523, 'bishamon_dev', 'oni_grep', 1, 'demo-mission-words'),
  (417, 'm1', 0.2602, 'kuro_hako', 'shinobi_ops', 2, 'dojo-delivery'),
  (418, 'm1', 0.2666, 'kage_sh', 'hana_py', 2, 'dojo-rack-cables'),
  (419, 'm1', 0.2697, 'kuro_hako', 'oni_grep', 1, 'dojo-delivery'),
  (420, 'm1', 0.27, 'taka_no_me', 'shinobi_ops', 1, 'dojo-intervals'),
  (421, 'm1', 0.2743, 'hana_py', 'mizu_stack', 1, 'demo-mission-reverse'),
  (422, 'm1', 0.2844, 'hana_py', 'bishamon_dev', 2, 'dojo-roman'),
  (423, 'm1', 0.303, 'tetsu_ci', 'mizu_stack', 2, 'dojo-intervals'),
  (424, 'm1', 0.3034, 'yuki_ops', 'oni_grep', 2, 'dojo-rle'),
  (425, 'm1', 0.3111, 'taka_no_me', 'shinobi_ops', 1, 'dojo-metro'),
  (426, 'm1', 0.3164, 'sora_net', 'hana_py', 1, 'dojo-build-order'),
  (427, 'm1', 0.3195, 'shinobi_ops', 'taka_no_me', 2, 'demo-mission-words'),
  (428, 'm1', 0.3207, 'shinobi_ops', 'kuro_hako', 1, 'dojo-delivery'),
  (429, 'm1', 0.3266, 'kuro_hako', 'bishamon_dev', 1, 'dojo-metro'),
  (430, 'm1', 0.3274, 'yuki_ops', 'bishamon_dev', 2, 'dojo-rack-cables'),
  (431, 'm1', 0.328, 'mizu_stack', 'hana_py', 2, 'dojo-top-ip'),
  (432, 'm1', 0.3305, 'yuki_ops', 'kage_sh', 1, 'demo-mission-words'),
  (433, 'm1', 0.3376, 'oni_grep', 'bishamon_dev', 2, 'dojo-top-ip'),
  (434, 'm1', 0.3411, 'mizu_stack', 'hana_py', 2, 'dojo-roman'),
  (435, 'm1', 0.3441, 'shinobi_ops', 'bishamon_dev', 1, 'dojo-build-order'),
  (436, 'm1', 0.3448, 'taka_no_me', 'kuro_hako', 1, 'demo-mission-words'),
  (437, 'm1', 0.3455, 'tetsu_ci', 'sora_net', 2, 'dojo-top-ip'),
  (438, 'm1', 0.3513, 'mizu_stack', 'tetsu_ci', 1, 'dojo-metro'),
  (439, 'm1', 0.3582, 'mizu_stack', 'tetsu_ci', 1, 'dojo-delivery'),
  (440, 'm1', 0.3615, 'mizu_stack', 'tetsu_ci', 1, 'dojo-intervals'),
  (441, 'm1', 0.362, 'oni_grep', 'bishamon_dev', 2, 'dojo-metro'),
  (442, 'm1', 0.3641, 'mizu_stack', 'sora_net', 2, 'dojo-edit-distance'),
  (443, 'm1', 0.3667, 'bishamon_dev', 'kuro_hako', 1, 'dojo-metro'),
  (444, 'm1', 0.3682, 'taka_no_me', 'yuki_ops', 1, 'dojo-build-order'),
  (445, 'm1', 0.3722, 'kuro_hako', 'bishamon_dev', 1, 'dojo-intervals'),
  (446, 'm1', 0.3827, 'yuki_ops', 'oni_grep', 2, 'dojo-rle'),
  (447, 'm1', 0.3881, 'taka_no_me', 'shinobi_ops', 1, 'dojo-edit-distance'),
  (448, 'm1', 0.3964, 'oni_grep', 'shinobi_ops', 2, 'dojo-delivery'),
  (449, 'm1', 0.3964, 'demo_student', 'sora_net', 1, 'dojo-edit-distance'),
  (450, 'm1', 0.3967, 'bishamon_dev', 'yuki_ops', 1, 'demo-mission-reverse'),
  (451, 'm1', 0.398, 'tetsu_ci', 'kage_sh', 2, 'dojo-metro'),
  (452, 'm1', 0.4041, 'oni_grep', 'hana_py', 1, 'dojo-build-order'),
  (453, 'm1', 0.4107, 'oni_grep', 'bishamon_dev', 2, 'dojo-stream-median'),
  (454, 'm1', 0.4119, 'tetsu_ci', 'mizu_stack', 2, 'demo-mission-words'),
  (455, 'm1', 0.4121, 'oni_grep', 'yuki_ops', 2, 'dojo-build-order'),
  (456, 'm1', 0.4191, 'sora_net', 'kage_sh', 1, 'dojo-stream-median'),
  (457, 'm1', 0.4201, 'hana_py', 'yuki_ops', 1, 'dojo-roman'),
  (458, 'm1', 0.4215, 'oni_grep', 'hana_py', 1, 'dojo-top-ip'),
  (459, 'm1', 0.4386, 'sora_net', 'bishamon_dev', 1, 'dojo-metro'),
  (460, 'm1', 0.4425, 'bishamon_dev', 'shinobi_ops', 2, 'dojo-delivery'),
  (461, 'm1', 0.4455, 'kage_sh', 'mizu_stack', 1, 'dojo-rack-cables'),
  (462, 'm1', 0.4468, 'yuki_ops', 'sora_net', 1, 'dojo-rle'),
  (463, 'm1', 0.4474, 'tetsu_ci', 'sora_net', 2, 'dojo-roman'),
  (464, 'm1', 0.453, 'shinobi_ops', 'kuro_hako', 1, 'dojo-top-ip'),
  (465, 'm1', 0.4632, 'taka_no_me', 'shinobi_ops', 1, 'dojo-top-ip'),
  (466, 'm1', 0.47, 'kuro_hako', 'bishamon_dev', 1, 'dojo-rle'),
  (467, 'm1', 0.4701, 'taka_no_me', 'kuro_hako', 1, 'dojo-roman'),
  (468, 'm1', 0.4737, 'taka_no_me', 'shinobi_ops', 2, 'dojo-metro'),
  (469, 'm1', 0.4762, 'mizu_stack', 'kage_sh', 1, 'dojo-stream-median'),
  (470, 'm1', 0.4798, 'taka_no_me', 'shinobi_ops', 1, 'demo-mission-words'),
  (471, 'm1', 0.4831, 'shinobi_ops', 'taka_no_me', 1, 'dojo-intervals'),
  (472, 'm1', 0.4886, 'sora_net', 'yuki_ops', 2, 'dojo-top-ip'),
  (473, 'm1', 0.494, 'bishamon_dev', 'shinobi_ops', 2, 'dojo-intervals'),
  (474, 'm1', 0.4946, 'yuki_ops', 'sora_net', 1, 'dojo-roman'),
  (475, 'm1', 0.4988, 'sora_net', 'mizu_stack', 1, 'dojo-rack-cables'),
  (476, 'm1', 0.5017, 'taka_no_me', 'shinobi_ops', 2, 'dojo-rle'),
  (477, 'm1', 0.5031, 'yuki_ops', 'kuro_hako', 2, 'dojo-delivery'),
  (478, 'm1', 0.5045, 'kage_sh', 'hana_py', 2, 'demo-mission-words'),
  (479, 'm1', 0.5104, 'shinobi_ops', 'kuro_hako', 1, 'dojo-build-order'),
  (480, 'm1', 0.5293, 'bishamon_dev', 'yuki_ops', 1, 'dojo-rack-cables'),
  (481, 'm1', 0.5294, 'hana_py', 'kage_sh', 1, 'dojo-delivery'),
  (482, 'm1', 0.5331, 'yuki_ops', 'oni_grep', 2, 'demo-mission-reverse'),
  (483, 'm1', 0.5336, 'demo_rival', 'kage_sh', 2, 'dojo-metro'),
  (484, 'm1', 0.536, 'bishamon_dev', 'taka_no_me', 2, 'demo-mission-reverse'),
  (485, 'm1', 0.5375, 'kuro_hako', 'bishamon_dev', 1, 'dojo-roman'),
  (486, 'm1', 0.5391, 'shinobi_ops', 'bishamon_dev', 1, 'demo-mission-words'),
  (487, 'm1', 0.545, 'mizu_stack', 'sora_net', 2, 'dojo-stream-median'),
  (488, 'm1', 0.5477, 'kuro_hako', 'sora_net', 1, 'dojo-top-ip'),
  (489, 'm1', 0.5533, 'shinobi_ops', 'taka_no_me', 2, 'dojo-top-ip'),
  (490, 'm1', 0.5552, 'mizu_stack', 'tetsu_ci', 2, 'dojo-top-ip'),
  (491, 'm1', 0.5601, 'hana_py', 'kage_sh', 1, 'demo-mission-reverse'),
  (492, 'm1', 0.5601, 'oni_grep', 'bishamon_dev', 2, 'dojo-metro'),
  (493, 'm1', 0.5646, 'shinobi_ops', 'taka_no_me', 2, 'dojo-roman'),
  (494, 'm1', 0.5671, 'oni_grep', 'bishamon_dev', 2, 'dojo-rle'),
  (495, 'm1', 0.5686, 'hana_py', 'yuki_ops', 1, 'dojo-rack-cables'),
  (496, 'm1', 0.5732, 'kuro_hako', 'shinobi_ops', 2, 'demo-mission-words'),
  (497, 'm1', 0.576, 'sora_net', 'yuki_ops', 2, 'dojo-metro'),
  (498, 'm1', 0.5771, 'bishamon_dev', 'kuro_hako', 1, 'dojo-intervals'),
  (499, 'm1', 0.579, 'oni_grep', 'kuro_hako', 2, 'dojo-edit-distance'),
  (500, 'm1', 0.5796, 'yuki_ops', 'sora_net', 1, 'dojo-roman'),
  (501, 'm1', 0.5857, 'hana_py', 'tetsu_ci', 1, 'dojo-rack-cables'),
  (502, 'm1', 0.5883, 'shinobi_ops', 'taka_no_me', 2, 'dojo-build-order'),
  (503, 'm1', 0.5913, 'yuki_ops', 'oni_grep', 2, 'demo-mission-words'),
  (504, 'm1', 0.5922, 'kage_sh', 'sora_net', 2, 'dojo-metro'),
  (505, 'm1', 0.5979, 'mizu_stack', 'yuki_ops', 2, 'dojo-build-order'),
  (506, 'm1', 0.5986, 'tetsu_ci', 'mizu_stack', 1, 'dojo-build-order'),
  (507, 'm1', 0.5999, 'shinobi_ops', 'sora_net', 1, 'demo-mission-words'),
  (508, 'm1', 0.6079, 'hana_py', 'oni_grep', 2, 'dojo-stream-median'),
  (509, 'm1', 0.6092, 'taka_no_me', 'bishamon_dev', 1, 'dojo-rack-cables'),
  (510, 'm1', 0.6121, 'oni_grep', 'yuki_ops', 1, 'dojo-delivery'),
  (511, 'm1', 0.6122, 'sora_net', 'hana_py', 1, 'dojo-rle'),
  (512, 'm1', 0.6237, 'kage_sh', 'sora_net', 1, 'dojo-rack-cables'),
  (513, 'm1', 0.624, 'hana_py', 'kage_sh', 1, 'dojo-rack-cables'),
  (514, 'm1', 0.6485, 'taka_no_me', 'bishamon_dev', 1, 'dojo-metro'),
  (515, 'm1', 0.6577, 'oni_grep', 'yuki_ops', 2, 'dojo-roman'),
  (516, 'm1', 0.6596, 'kuro_hako', 'bishamon_dev', 1, 'dojo-intervals'),
  (517, 'm1', 0.6664, 'shinobi_ops', 'taka_no_me', 2, 'dojo-intervals'),
  (518, 'm1', 0.6718, 'taka_no_me', 'shinobi_ops', 1, 'dojo-edit-distance'),
  (519, 'm1', 0.7012, 'oni_grep', 'yuki_ops', 2, 'dojo-delivery'),
  (520, 'm1', 0.7129, 'shinobi_ops', 'kuro_hako', 1, 'dojo-roman'),
  (521, 'm1', 0.7204, 'kuro_hako', 'taka_no_me', 2, 'dojo-rle'),
  (522, 'm1', 0.7248, 'oni_grep', 'hana_py', 1, 'demo-mission-reverse'),
  (523, 'm1', 0.7262, 'kage_sh', 'sora_net', 1, 'dojo-top-ip'),
  (524, 'm1', 0.7316, 'kuro_hako', 'shinobi_ops', 1, 'dojo-roman'),
  (525, 'm1', 0.7338, 'sora_net', 'kuro_hako', 2, 'dojo-rack-cables'),
  (526, 'm1', 0.7343, 'bishamon_dev', 'oni_grep', 1, 'dojo-rle'),
  (527, 'm1', 0.7581, 'taka_no_me', 'shinobi_ops', 1, 'dojo-roman'),
  (528, 'm1', 0.7623, 'kage_sh', 'oni_grep', 2, 'dojo-edit-distance'),
  (529, 'm1', 0.763, 'sora_net', 'kage_sh', 1, 'dojo-edit-distance'),
  (530, 'm1', 0.7634, 'shinobi_ops', 'bishamon_dev', 1, 'dojo-roman'),
  (531, 'm1', 0.7641, 'mizu_stack', 'tetsu_ci', 1, 'dojo-roman'),
  (532, 'm1', 0.7653, 'tetsu_ci', 'mizu_stack', 1, 'dojo-edit-distance'),
  (533, 'm1', 0.7664, 'hana_py', 'oni_grep', 1, 'dojo-rle'),
  (534, 'm1', 0.7681, 'shinobi_ops', 'kuro_hako', 1, 'dojo-metro'),
  (535, 'm1', 0.7779, 'oni_grep', 'sora_net', 1, 'dojo-build-order'),
  (536, 'm1', 0.7843, 'sora_net', 'shinobi_ops', 2, 'dojo-edit-distance'),
  (537, 'm1', 0.7965, 'shinobi_ops', 'taka_no_me', 1, 'dojo-rack-cables'),
  (538, 'm1', 0.7983, 'taka_no_me', 'kuro_hako', 1, 'dojo-intervals'),
  (539, 'm1', 0.7988, 'kage_sh', 'yuki_ops', 2, 'dojo-edit-distance'),
  (540, 'm1', 0.7995, 'oni_grep', 'taka_no_me', 2, 'dojo-stream-median'),
  (541, 'm1', 0.8049, 'bishamon_dev', 'hana_py', 1, 'dojo-rle'),
  (542, 'm1', 0.8076, 'shinobi_ops', 'taka_no_me', 2, 'dojo-roman'),
  (543, 'm1', 0.8106, 'oni_grep', 'bishamon_dev', 2, 'dojo-edit-distance'),
  (544, 'm1', 0.8115, 'tetsu_ci', 'sora_net', 2, 'dojo-delivery'),
  (545, 'm1', 0.8193, 'oni_grep', 'hana_py', 1, 'demo-mission-words'),
  (546, 'm1', 0.8299, 'oni_grep', 'kuro_hako', 2, 'dojo-top-ip'),
  (547, 'm1', 0.8317, 'kage_sh', 'kuro_hako', 2, 'dojo-intervals'),
  (548, 'm1', 0.8385, 'bishamon_dev', 'taka_no_me', 2, 'dojo-rle'),
  (549, 'm1', 0.8395, 'bishamon_dev', 'kuro_hako', 2, 'demo-mission-reverse'),
  (550, 'm1', 0.847, 'oni_grep', 'bishamon_dev', 2, 'dojo-rack-cables'),
  (551, 'm1', 0.8483, 'kage_sh', 'hana_py', 2, 'dojo-rle'),
  (552, 'm1', 0.8625, 'kage_sh', 'yuki_ops', 2, 'dojo-delivery'),
  (553, 'm1', 0.8663, 'kage_sh', 'tetsu_ci', 1, 'dojo-roman'),
  (554, 'm1', 0.8688, 'kuro_hako', 'bishamon_dev', 1, 'dojo-rack-cables'),
  (555, 'm1', 0.8823, 'kage_sh', 'sora_net', 2, 'dojo-rle'),
  (556, 'm1', 0.8851, 'tetsu_ci', 'mizu_stack', 2, 'dojo-edit-distance'),
  (557, 'm1', 0.8946, 'taka_no_me', 'shinobi_ops', 1, 'dojo-roman'),
  (558, 'm1', 0.9006, 'yuki_ops', 'mizu_stack', 1, 'dojo-intervals'),
  (559, 'm1', 0.9173, 'taka_no_me', 'kuro_hako', 1, 'demo-mission-words'),
  (560, 'm1', 0.9252, 'kage_sh', 'hana_py', 2, 'dojo-top-ip'),
  (561, 'm1', 0.9261, 'yuki_ops', 'sora_net', 1, 'dojo-roman'),
  (562, 'm1', 0.9282, 'oni_grep', 'hana_py', 1, 'dojo-top-ip'),
  (563, 'm1', 0.9382, 'kuro_hako', 'bishamon_dev', 2, 'dojo-roman'),
  (564, 'm1', 0.9463, 'oni_grep', 'bishamon_dev', 2, 'dojo-stream-median'),
  (565, 'm1', 0.9527, 'tetsu_ci', 'sora_net', 2, 'dojo-edit-distance'),
  (566, 'm1', 0.9574, 'taka_no_me', 'shinobi_ops', 1, 'demo-mission-reverse'),
  (567, 'm1', 0.9585, 'hana_py', 'kage_sh', 1, 'dojo-intervals'),
  (568, 'm1', 0.9644, 'yuki_ops', 'shinobi_ops', 2, 'dojo-delivery'),
  (569, 'm1', 0.9666, 'oni_grep', 'yuki_ops', 2, 'demo-mission-words'),
  (570, 'm1', 0.9793, 'yuki_ops', 'hana_py', 1, 'dojo-intervals'),
  (571, 'cur', 0.0226, 'hana_py', 'mizu_stack', 1, 'dojo-build-order'),
  (572, 'cur', 0.0265, 'mizu_stack', 'bishamon_dev', 2, 'demo-mission-reverse'),
  (573, 'cur', 0.027, 'taka_no_me', 'bishamon_dev', 1, 'dojo-metro'),
  (574, 'cur', 0.0382, 'tetsu_ci', 'hana_py', 2, 'dojo-delivery'),
  (575, 'cur', 0.0407, 'bishamon_dev', 'kuro_hako', 2, 'dojo-edit-distance'),
  (576, 'cur', 0.0456, 'yuki_ops', 'bishamon_dev', 2, 'dojo-delivery'),
  (577, 'cur', 0.0607, 'kuro_hako', 'bishamon_dev', 2, 'demo-mission-words'),
  (578, 'cur', 0.0669, 'shinobi_ops', 'kuro_hako', 1, 'dojo-build-order'),
  (579, 'cur', 0.0703, 'kage_sh', 'sora_net', 2, 'dojo-intervals'),
  (580, 'cur', 0.0746, 'mizu_stack', 'kuro_hako', 2, 'dojo-edit-distance'),
  (581, 'cur', 0.0784, 'shinobi_ops', 'yuki_ops', 1, 'dojo-top-ip'),
  (582, 'cur', 0.083, 'yuki_ops', 'hana_py', 1, 'demo-mission-words'),
  (583, 'cur', 0.0982, 'tetsu_ci', 'mizu_stack', 1, 'dojo-rack-cables'),
  (584, 'cur', 0.0989, 'hana_py', 'yuki_ops', 2, 'dojo-build-order'),
  (585, 'cur', 0.1076, 'tetsu_ci', 'hana_py', 2, 'dojo-top-ip'),
  (586, 'cur', 0.1117, 'mizu_stack', 'hana_py', 1, 'dojo-edit-distance'),
  (587, 'cur', 0.1224, 'taka_no_me', 'kuro_hako', 1, 'dojo-delivery'),
  (588, 'cur', 0.1235, 'sora_net', 'hana_py', 2, 'demo-mission-reverse'),
  (589, 'cur', 0.1249, 'sora_net', 'yuki_ops', 2, 'dojo-intervals'),
  (590, 'cur', 0.1272, 'hana_py', 'yuki_ops', 1, 'dojo-delivery'),
  (591, 'cur', 0.1353, 'bishamon_dev', 'kuro_hako', 2, 'dojo-intervals'),
  (592, 'cur', 0.1466, 'sora_net', 'kage_sh', 1, 'dojo-intervals'),
  (593, 'cur', 0.1599, 'taka_no_me', 'kuro_hako', 1, 'dojo-roman'),
  (594, 'cur', 0.1648, 'taka_no_me', 'shinobi_ops', 1, 'dojo-rle'),
  (595, 'cur', 0.1651, 'taka_no_me', 'shinobi_ops', 1, 'dojo-delivery'),
  (596, 'cur', 0.1715, 'kuro_hako', 'sora_net', 1, 'dojo-roman'),
  (597, 'cur', 0.1781, 'taka_no_me', 'shinobi_ops', 1, 'dojo-intervals'),
  (598, 'cur', 0.1805, 'bishamon_dev', 'yuki_ops', 1, 'dojo-edit-distance'),
  (599, 'cur', 0.1858, 'hana_py', 'mizu_stack', 1, 'demo-mission-reverse'),
  (600, 'cur', 0.1882, 'bishamon_dev', 'kuro_hako', 2, 'dojo-delivery'),
  (601, 'cur', 0.1886, 'kuro_hako', 'taka_no_me', 2, 'dojo-edit-distance'),
  (602, 'cur', 0.1902, 'oni_grep', 'bishamon_dev', 2, 'dojo-top-ip'),
  (603, 'cur', 0.1914, 'sora_net', 'hana_py', 2, 'dojo-build-order'),
  (604, 'cur', 0.1947, 'taka_no_me', 'kuro_hako', 1, 'demo-mission-reverse'),
  (605, 'cur', 0.2176, 'taka_no_me', 'oni_grep', 1, 'demo-mission-reverse'),
  (606, 'cur', 0.2257, 'tetsu_ci', 'kage_sh', 2, 'dojo-stream-median'),
  (607, 'cur', 0.226, 'oni_grep', 'yuki_ops', 1, 'dojo-stream-median'),
  (608, 'cur', 0.2316, 'yuki_ops', 'hana_py', 2, 'dojo-build-order'),
  (609, 'cur', 0.2328, 'hana_py', 'sora_net', 1, 'demo-mission-reverse'),
  (610, 'cur', 0.2384, 'tetsu_ci', 'mizu_stack', 2, 'dojo-delivery'),
  (611, 'cur', 0.2413, 'oni_grep', 'mizu_stack', 1, 'dojo-top-ip'),
  (612, 'cur', 0.2475, 'kage_sh', 'mizu_stack', 1, 'dojo-rle'),
  (613, 'cur', 0.2519, 'bishamon_dev', 'hana_py', 1, 'dojo-top-ip'),
  (614, 'cur', 0.2636, 'oni_grep', 'bishamon_dev', 2, 'demo-mission-reverse'),
  (615, 'cur', 0.2649, 'kage_sh', 'oni_grep', 2, 'demo-mission-words'),
  (616, 'cur', 0.2779, 'oni_grep', 'yuki_ops', 1, 'dojo-metro'),
  (617, 'cur', 0.288, 'kuro_hako', 'oni_grep', 1, 'dojo-metro'),
  (618, 'cur', 0.2889, 'yuki_ops', 'oni_grep', 2, 'demo-mission-words'),
  (619, 'cur', 0.2996, 'oni_grep', 'kuro_hako', 2, 'dojo-metro'),
  (620, 'cur', 0.3047, 'taka_no_me', 'kuro_hako', 1, 'dojo-roman'),
  (621, 'cur', 0.305, 'tetsu_ci', 'mizu_stack', 1, 'dojo-stream-median'),
  (622, 'cur', 0.3063, 'mizu_stack', 'tetsu_ci', 1, 'dojo-build-order'),
  (623, 'cur', 0.3101, 'hana_py', 'sora_net', 2, 'dojo-metro'),
  (624, 'cur', 0.3126, 'taka_no_me', 'kuro_hako', 1, 'dojo-stream-median'),
  (625, 'cur', 0.3179, 'shinobi_ops', 'kuro_hako', 1, 'dojo-rack-cables'),
  (626, 'cur', 0.3181, 'kuro_hako', 'shinobi_ops', 2, 'dojo-intervals'),
  (627, 'cur', 0.3238, 'hana_py', 'bishamon_dev', 2, 'dojo-stream-median'),
  (628, 'cur', 0.3267, 'taka_no_me', 'shinobi_ops', 1, 'dojo-edit-distance'),
  (629, 'cur', 0.3352, 'oni_grep', 'hana_py', 1, 'demo-mission-words'),
  (630, 'cur', 0.3569, 'shinobi_ops', 'kuro_hako', 2, 'dojo-top-ip'),
  (631, 'cur', 0.3622, 'kuro_hako', 'bishamon_dev', 2, 'dojo-stream-median'),
  (632, 'cur', 0.3742, 'yuki_ops', 'hana_py', 2, 'dojo-edit-distance'),
  (633, 'cur', 0.3877, 'hana_py', 'mizu_stack', 1, 'dojo-intervals'),
  (634, 'cur', 0.4076, 'kuro_hako', 'shinobi_ops', 2, 'demo-mission-words'),
  (635, 'cur', 0.4144, 'kuro_hako', 'taka_no_me', 2, 'dojo-metro'),
  (636, 'cur', 0.4256, 'kuro_hako', 'bishamon_dev', 2, 'demo-mission-reverse'),
  (637, 'cur', 0.428, 'taka_no_me', 'shinobi_ops', 2, 'dojo-rack-cables'),
  (638, 'cur', 0.4338, 'yuki_ops', 'taka_no_me', 2, 'dojo-build-order'),
  (639, 'cur', 0.4413, 'taka_no_me', 'shinobi_ops', 1, 'dojo-edit-distance'),
  (640, 'cur', 0.4502, 'tetsu_ci', 'mizu_stack', 2, 'dojo-rle'),
  (641, 'cur', 0.4503, 'tetsu_ci', 'kage_sh', 2, 'dojo-stream-median'),
  (642, 'cur', 0.4544, 'kage_sh', 'oni_grep', 2, 'dojo-intervals'),
  (643, 'cur', 0.4592, 'hana_py', 'mizu_stack', 1, 'demo-mission-words'),
  (644, 'cur', 0.4742, 'shinobi_ops', 'taka_no_me', 2, 'demo-mission-reverse'),
  (645, 'cur', 0.5028, 'oni_grep', 'bishamon_dev', 1, 'demo-mission-words'),
  (646, 'cur', 0.5179, 'shinobi_ops', 'taka_no_me', 2, 'dojo-build-order'),
  (647, 'cur', 0.5187, 'kuro_hako', 'bishamon_dev', 1, 'demo-mission-reverse'),
  (648, 'cur', 0.527, 'tetsu_ci', 'yuki_ops', 2, 'demo-mission-reverse'),
  (649, 'cur', 0.5273, 'bishamon_dev', 'sora_net', 1, 'dojo-delivery'),
  (650, 'cur', 0.5281, 'bishamon_dev', 'kuro_hako', 2, 'demo-mission-reverse'),
  (651, 'cur', 0.5335, 'tetsu_ci', 'mizu_stack', 1, 'dojo-intervals'),
  (652, 'cur', 0.5348, 'taka_no_me', 'bishamon_dev', 1, 'dojo-roman'),
  (653, 'cur', 0.5354, 'tetsu_ci', 'oni_grep', 2, 'demo-mission-reverse'),
  (654, 'cur', 0.5411, 'oni_grep', 'yuki_ops', 1, 'dojo-metro'),
  (655, 'cur', 0.5419, 'bishamon_dev', 'kuro_hako', 2, 'dojo-intervals'),
  (656, 'cur', 0.5597, 'bishamon_dev', 'oni_grep', 1, 'dojo-build-order'),
  (657, 'cur', 0.5625, 'taka_no_me', 'shinobi_ops', 1, 'dojo-metro'),
  (658, 'cur', 0.5766, 'shinobi_ops', 'bishamon_dev', 1, 'dojo-roman'),
  (659, 'cur', 0.588, 'tetsu_ci', 'kage_sh', 2, 'dojo-delivery'),
  (660, 'cur', 0.6006, 'kage_sh', 'tetsu_ci', 1, 'dojo-stream-median'),
  (661, 'cur', 0.6071, 'oni_grep', 'yuki_ops', 1, 'dojo-intervals'),
  (662, 'cur', 0.6107, 'kuro_hako', 'bishamon_dev', 1, 'dojo-metro'),
  (663, 'cur', 0.638, 'tetsu_ci', 'mizu_stack', 1, 'dojo-intervals'),
  (664, 'cur', 0.6393, 'sora_net', 'mizu_stack', 1, 'dojo-rack-cables'),
  (665, 'cur', 0.672, 'oni_grep', 'yuki_ops', 1, 'dojo-delivery'),
  (666, 'cur', 0.6887, 'taka_no_me', 'shinobi_ops', 2, 'dojo-build-order'),
  (667, 'cur', 0.6909, 'hana_py', 'kuro_hako', 2, 'dojo-stream-median'),
  (668, 'cur', 0.6954, 'bishamon_dev', 'shinobi_ops', 1, 'demo-mission-reverse'),
  (669, 'cur', 0.6956, 'yuki_ops', 'hana_py', 1, 'dojo-top-ip'),
  (670, 'cur', 0.6986, 'oni_grep', 'taka_no_me', 2, 'dojo-edit-distance'),
  (671, 'cur', 0.7015, 'shinobi_ops', 'kuro_hako', 1, 'dojo-roman'),
  (672, 'cur', 0.7093, 'shinobi_ops', 'kuro_hako', 1, 'dojo-roman'),
  (673, 'cur', 0.7216, 'oni_grep', 'yuki_ops', 1, 'dojo-stream-median'),
  (674, 'cur', 0.7253, 'tetsu_ci', 'kage_sh', 2, 'dojo-delivery'),
  (675, 'cur', 0.7264, 'kage_sh', 'tetsu_ci', 2, 'dojo-stream-median'),
  (676, 'cur', 0.7289, 'kage_sh', 'hana_py', 2, 'dojo-intervals'),
  (677, 'cur', 0.7406, 'taka_no_me', 'shinobi_ops', 1, 'dojo-edit-distance'),
  (678, 'cur', 0.7458, 'mizu_stack', 'sora_net', 2, 'dojo-stream-median'),
  (679, 'cur', 0.7542, 'shinobi_ops', 'kuro_hako', 1, 'dojo-stream-median'),
  (680, 'cur', 0.7555, 'oni_grep', 'kuro_hako', 2, 'dojo-metro'),
  (681, 'cur', 0.7586, 'bishamon_dev', 'kuro_hako', 2, 'dojo-rle'),
  (682, 'cur', 0.7594, 'kage_sh', 'mizu_stack', 1, 'dojo-stream-median'),
  (683, 'cur', 0.7643, 'taka_no_me', 'kuro_hako', 1, 'dojo-roman'),
  (684, 'cur', 0.7646, 'sora_net', 'yuki_ops', 2, 'dojo-rle'),
  (685, 'cur', 0.7654, 'mizu_stack', 'tetsu_ci', 1, 'dojo-metro'),
  (686, 'cur', 0.7727, 'kuro_hako', 'bishamon_dev', 2, 'dojo-stream-median'),
  (687, 'cur', 0.777, 'bishamon_dev', 'hana_py', 1, 'dojo-roman'),
  (688, 'cur', 0.7787, 'shinobi_ops', 'bishamon_dev', 1, 'demo-mission-words'),
  (689, 'cur', 0.7832, 'mizu_stack', 'sora_net', 1, 'dojo-metro'),
  (690, 'cur', 0.7847, 'taka_no_me', 'shinobi_ops', 1, 'dojo-intervals'),
  (691, 'cur', 0.7873, 'yuki_ops', 'kage_sh', 1, 'demo-mission-words'),
  (692, 'cur', 0.7879, 'oni_grep', 'bishamon_dev', 2, 'dojo-top-ip'),
  (693, 'cur', 0.7998, 'tetsu_ci', 'mizu_stack', 2, 'demo-mission-reverse'),
  (694, 'cur', 0.8006, 'kage_sh', 'sora_net', 1, 'dojo-metro'),
  (695, 'cur', 0.8094, 'sora_net', 'hana_py', 2, 'dojo-rle'),
  (696, 'cur', 0.8153, 'sora_net', 'oni_grep', 1, 'dojo-metro'),
  (697, 'cur', 0.8288, 'oni_grep', 'kuro_hako', 2, 'dojo-rack-cables'),
  (698, 'cur', 0.8328, 'kage_sh', 'bishamon_dev', 2, 'dojo-edit-distance'),
  (699, 'cur', 0.8334, 'shinobi_ops', 'bishamon_dev', 1, 'demo-mission-reverse'),
  (700, 'cur', 0.858, 'taka_no_me', 'shinobi_ops', 1, 'dojo-rack-cables'),
  (701, 'cur', 0.8838, 'tetsu_ci', 'mizu_stack', 2, 'dojo-stream-median'),
  (702, 'cur', 0.8864, 'sora_net', 'kage_sh', 1, 'dojo-build-order'),
  (703, 'cur', 0.8974, 'shinobi_ops', 'bishamon_dev', 1, 'dojo-rle'),
  (704, 'cur', 0.8977, 'hana_py', 'oni_grep', 2, 'dojo-edit-distance'),
  (705, 'cur', 0.898, 'hana_py', 'oni_grep', 2, 'demo-mission-reverse'),
  (706, 'cur', 0.8997, 'oni_grep', 'yuki_ops', 2, 'dojo-roman'),
  (707, 'cur', 0.9085, 'kuro_hako', 'shinobi_ops', 2, 'dojo-delivery'),
  (708, 'cur', 0.9129, 'kage_sh', 'sora_net', 2, 'dojo-edit-distance'),
  (709, 'cur', 0.9265, 'tetsu_ci', 'sora_net', 2, 'dojo-top-ip'),
  (710, 'cur', 0.9327, 'taka_no_me', 'shinobi_ops', 1, 'dojo-top-ip'),
  (711, 'cur', 0.9332, 'kage_sh', 'hana_py', 1, 'dojo-intervals'),
  (712, 'cur', 0.9449, 'yuki_ops', 'sora_net', 1, 'demo-mission-words'),
  (713, 'cur', 0.9449, 'bishamon_dev', 'sora_net', 1, 'demo-mission-words'),
  (714, 'cur', 0.9469, 'sora_net', 'yuki_ops', 2, 'dojo-top-ip'),
  (715, 'cur', 0.9479, 'bishamon_dev', 'yuki_ops', 1, 'dojo-roman'),
  (716, 'cur', 0.9499, 'sora_net', 'yuki_ops', 2, 'demo-mission-reverse'),
  (717, 'cur', 0.9519, 'shinobi_ops', 'yuki_ops', 1, 'dojo-metro'),
  (718, 'cur', 0.9538, 'taka_no_me', 'shinobi_ops', 1, 'dojo-intervals'),
  (719, 'cur', 0.9587, 'hana_py', 'kage_sh', 1, 'dojo-top-ip'),
  (720, 'cur', 0.9587, 'hana_py', 'kage_sh', 1, 'dojo-rack-cables'),
  (721, 'wk', 0.0405, 'oni_grep', 'yuki_ops', 1, 'dojo-top-ip'),
  (722, 'wk', 0.0645, 'shinobi_ops', 'taka_no_me', 2, 'dojo-edit-distance'),
  (723, 'wk', 0.1066, 'kuro_hako', 'bishamon_dev', 1, 'dojo-rack-cables'),
  (724, 'wk', 0.1523, 'shinobi_ops', 'taka_no_me', 1, 'dojo-edit-distance'),
  (725, 'wk', 0.1718, 'tetsu_ci', 'mizu_stack', 1, 'demo-mission-words'),
  (726, 'wk', 0.1927, 'bishamon_dev', 'yuki_ops', 1, 'dojo-roman'),
  (727, 'wk', 0.1982, 'tetsu_ci', 'kage_sh', 2, 'demo-mission-words'),
  (728, 'wk', 0.2128, 'taka_no_me', 'kuro_hako', 1, 'dojo-roman'),
  (729, 'wk', 0.2275, 'kage_sh', 'mizu_stack', 1, 'dojo-stream-median'),
  (730, 'wk', 0.2404, 'mizu_stack', 'hana_py', 2, 'dojo-build-order'),
  (731, 'wk', 0.2411, 'tetsu_ci', 'mizu_stack', 2, 'dojo-rle'),
  (732, 'wk', 0.2585, 'mizu_stack', 'tetsu_ci', 2, 'dojo-edit-distance'),
  (733, 'wk', 0.2917, 'hana_py', 'yuki_ops', 2, 'demo-mission-words'),
  (734, 'wk', 0.2987, 'kuro_hako', 'oni_grep', 1, 'dojo-top-ip'),
  (735, 'wk', 0.3084, 'sora_net', 'hana_py', 1, 'dojo-rle'),
  (736, 'wk', 0.31, 'ren_git', 'tetsu_ci', 1, 'demo-mission-reverse'),
  (737, 'wk', 0.314, 'kuro_hako', 'taka_no_me', 2, 'demo-mission-reverse'),
  (738, 'wk', 0.3605, 'kuro_hako', 'oni_grep', 1, 'dojo-metro'),
  (739, 'wk', 0.3951, 'kuro_hako', 'oni_grep', 1, 'dojo-roman'),
  (740, 'wk', 0.4082, 'oni_grep', 'kuro_hako', 2, 'dojo-build-order'),
  (741, 'wk', 0.412, 'kuro_hako', 'bishamon_dev', 2, 'demo-mission-words'),
  (742, 'wk', 0.4352, 'kuro_hako', 'bishamon_dev', 1, 'dojo-metro'),
  (743, 'wk', 0.437, 'oni_grep', 'bishamon_dev', 1, 'dojo-intervals'),
  (744, 'wk', 0.4855, 'hana_py', 'yuki_ops', 1, 'dojo-build-order'),
  (745, 'wk', 0.49, 'tetsu_ci', 'oni_grep', 2, 'dojo-metro'),
  (746, 'wk', 0.5479, 'sora_net', 'yuki_ops', 2, 'dojo-delivery'),
  (747, 'wk', 0.5602, 'oni_grep', 'mizu_stack', 1, 'dojo-roman'),
  (748, 'wk', 0.5614, 'sora_net', 'kage_sh', 1, 'dojo-build-order'),
  (749, 'wk', 0.57, 'mizu_stack', 'ren_git', 1, 'dojo-rle'),
  (750, 'wk', 0.5952, 'kuro_hako', 'bishamon_dev', 1, 'dojo-intervals'),
  (751, 'wk', 0.6128, 'shinobi_ops', 'taka_no_me', 2, 'dojo-stream-median'),
  (752, 'wk', 0.6437, 'kuro_hako', 'bishamon_dev', 1, 'dojo-top-ip'),
  (753, 'wk', 0.6486, 'oni_grep', 'sora_net', 1, 'demo-mission-words'),
  (754, 'wk', 0.6863, 'kuro_hako', 'taka_no_me', 2, 'dojo-intervals'),
  (755, 'wk', 0.7237, 'hana_py', 'oni_grep', 2, 'dojo-metro'),
  (756, 'wk', 0.7771, 'mizu_stack', 'kage_sh', 1, 'demo-mission-reverse'),
  (757, 'wk', 0.793, 'tetsu_ci', 'sora_net', 2, 'demo-mission-words'),
  (758, 'wk', 0.83, 'ren_git', 'kage_sh', 2, 'demo-mission-words'),
  (759, 'wk', 0.84, 'hana_py', 'sora_net', 2, 'dojo-roman'),
  (760, 'wk', 0.8586, 'tetsu_ci', 'mizu_stack', 1, 'dojo-delivery'),
  (761, 'wk', 0.9125, 'oni_grep', 'bishamon_dev', 2, 'dojo-top-ip'),
  (762, 'wk', 0.9636, 'mizu_stack', 'tetsu_ci', 2, 'dojo-rack-cables'),
  (763, 'wk', 0.9762, 'hana_py', 'sora_net', 2, 'dojo-roman')
;

DO $$
DECLARE
  d record;
  ra int;
  rb int;
  delta int;
  race interval;
BEGIN
  IF EXISTS (SELECT 1 FROM core.duels x
             JOIN seed_uid ua ON ua.user_id = x.challenger_id AND ua.is_new
             JOIN seed_uid ub ON ub.user_id = x.opponent_id AND ub.is_new
             WHERE x.mode = 'ranked') THEN
    RETURN;
  END IF;

  CREATE TEMP TABLE seed_elo (user_id bigint PRIMARY KEY, rating int, at timestamptz) ON COMMIT DROP;
  FOR d IN
    SELECT sd.n, ua.user_id AS ca, ub.user_id AS cb, sd.winner, t.id AS task_id, pg_temp.seed_at(sd.win, sd.f) AS at
    FROM seed_duels sd
    JOIN seed_uid ua ON ua.nick = sd.a AND NOT ua.rated
    JOIN seed_uid ub ON ub.nick = sd.b AND NOT ub.rated
    JOIN core.tasks t ON t.slug = sd.slug AND t.course_id IS NULL
    ORDER BY at, sd.n
  LOOP
    INSERT INTO seed_elo VALUES (d.ca, 1000, d.at), (d.cb, 1000, d.at) ON CONFLICT (user_id) DO NOTHING;
    SELECT rating INTO ra FROM seed_elo WHERE user_id = d.ca;
    SELECT rating INTO rb FROM seed_elo WHERE user_id = d.cb;
    IF d.winner = 1 THEN
      delta := round((32 * (1 - 1 / (1 + power(10::float8, (rb - ra) / 400.0))))::numeric);
    ELSE
      delta := -round((32 * (1 - 1 / (1 + power(10::float8, (ra - rb) / 400.0))))::numeric);
    END IF;
    race := make_interval(mins => 4 + (d.n * 7) % 22, secs => (d.n * 13) % 60);
    INSERT INTO core.duels (task_id, challenger_id, opponent_id, mode, status, winner_id, created_at, started_at, finished_at,
                            challenger_rating_before, challenger_rating_after, opponent_rating_before, opponent_rating_after)
    VALUES (d.task_id, d.ca, d.cb, 'ranked', 'finished', CASE WHEN d.winner = 1 THEN d.ca ELSE d.cb END,
            d.at - race - make_interval(mins => 1 + d.n % 9), d.at - race, d.at,
            ra, ra + delta, rb, rb - delta);
    UPDATE seed_elo SET rating = ra + delta, at = d.at WHERE user_id = d.ca;
    UPDATE seed_elo SET rating = rb - delta, at = d.at WHERE user_id = d.cb;
  END LOOP;

  INSERT INTO core.duel_ratings (user_id, rating, updated_at)
  SELECT user_id, rating, at FROM seed_elo
  ON CONFLICT (user_id) DO NOTHING;
END $$;

-- 5. Лента соперников, у которых её ещё нет: сдачи и дуэли по времени.
WITH quiet AS (
  SELECT user_id FROM seed_uid WHERE is_new AND quiet
), firsts AS (
  SELECT s.user_id, s.task_id, min(s.created_at) AS at
  FROM core.submissions s
  WHERE s.status = 'passed' AND NOT s.dry_run AND s.user_id IN (SELECT user_id FROM quiet)
  GROUP BY s.user_id, s.task_id
), cum AS (
  SELECT f.user_id, f.at, t.title, pg_temp.seed_points(t.difficulty) AS points,
         sum(pg_temp.seed_points(t.difficulty)) OVER (PARTITION BY f.user_id ORDER BY f.at, f.task_id)::int AS total
  FROM firsts f JOIN core.tasks t ON t.id = f.task_id
), sides AS (
  SELECT d.id, d.finished_at AS at, d.challenger_id AS user_id, d.winner_id = d.challenger_id AS won,
         abs(d.challenger_rating_after - d.challenger_rating_before) AS delta, d.challenger_rating_after AS rating_after
  FROM core.duels d WHERE d.mode = 'ranked' AND d.status = 'finished' AND d.challenger_id IN (SELECT user_id FROM quiet)
  UNION ALL
  SELECT d.id, d.finished_at, d.opponent_id, d.winner_id = d.opponent_id,
         abs(d.opponent_rating_after - d.opponent_rating_before), d.opponent_rating_after
  FROM core.duels d WHERE d.mode = 'ranked' AND d.status = 'finished' AND d.opponent_id IN (SELECT user_id FROM quiet)
), wins AS (
  SELECT s.*, pg_temp.seed_dan(s.rating_after) AS dan,
         max(pg_temp.seed_dan(s.rating_after)) OVER (PARTITION BY s.user_id ORDER BY s.at, s.id
                                                     ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS prev_dan
  FROM sides s WHERE s.won
), feed AS (
  SELECT c.user_id, c.at, 1 AS ord, 'submission_passed' AS kind, 'сдана задача «' || c.title || '»' AS title, '+' || c.points AS gain
  FROM cum c
  UNION ALL
  SELECT c.user_id, c.at, 2, 'rank_increased', 'ранг вырос — ' || pg_temp.seed_kyu(c.total) || ' кю', ''
  FROM cum c
  WHERE c.total > c.points AND pg_temp.seed_kyu(c.total) < pg_temp.seed_kyu(c.total - c.points)
  UNION ALL
  SELECT s.user_id, s.at, 1, 'duel_played',
         CASE WHEN s.won THEN 'дуэль сыграна — победа' ELSE 'дуэль сыграна — поражение' END,
         CASE WHEN s.won THEN '+' ELSE '−' END || s.delta || ' Эло'
  FROM sides s
  UNION ALL
  SELECT w.user_id, w.at, 2, 'rank_increased', 'ранг вырос — ' || w.dan || ' дан', ''
  FROM wins w
  WHERE w.dan IS NOT NULL AND (w.prev_dan IS NULL OR w.dan > w.prev_dan)
)
INSERT INTO core.activity (user_id, kind, title, gain, occurred_at)
SELECT user_id, kind, title, gain, at FROM feed ORDER BY at, user_id, ord;

-- Снимок ранга: очки додзё и кю — итог сдач, дан — лучший, достигнутый
-- победой (так его ведёт activity). Соперникам — всегда, демо-аккаунтам —
-- только если у них уже есть снимок (очки выросли на сдачи этого файла).
INSERT INTO core.activity_rank_snapshot (user_id, dojo_points, kyu, dan, updated_at)
SELECT u.user_id, x.points, pg_temp.seed_kyu(x.points),
       (SELECT max(pg_temp.seed_dan(CASE WHEN d.challenger_id = u.user_id THEN d.challenger_rating_after ELSE d.opponent_rating_after END))
        FROM core.duels d WHERE d.mode = 'ranked' AND d.status = 'finished' AND d.winner_id = u.user_id),
       now()
FROM seed_uid u
CROSS JOIN LATERAL (
  SELECT coalesce(sum(pg_temp.seed_points(t.difficulty)), 0)::int AS points
  FROM (SELECT DISTINCT task_id FROM core.submissions
        WHERE user_id = u.user_id AND status = 'passed' AND NOT dry_run) s
  JOIN core.tasks t ON t.id = s.task_id
) x
WHERE u.is_new AND u.quiet
ON CONFLICT (user_id) DO UPDATE SET dojo_points = EXCLUDED.dojo_points, kyu = EXCLUDED.kyu, dan = EXCLUDED.dan, updated_at = now();

UPDATE core.activity_rank_snapshot r
SET dojo_points = x.points, kyu = pg_temp.seed_kyu(x.points), updated_at = now()
FROM (
  SELECT np.user_id, (SELECT sum(pg_temp.seed_points(t.difficulty))::int
                      FROM (SELECT DISTINCT task_id FROM core.submissions
                            WHERE user_id = np.user_id AND status = 'passed' AND NOT dry_run) s
                      JOIN core.tasks t ON t.id = s.task_id) AS points
  FROM (SELECT DISTINCT user_id FROM seed_new_passes) np
  JOIN seed_uid u ON u.user_id = np.user_id AND NOT u.is_new
) x
WHERE r.user_id = x.user_id;

-- Дата регистрации соперника — за сутки до его первой сдачи или дуэли.
UPDATE core.users usr
SET created_at = e.first_at - interval '26 hours', updated_at = e.first_at - interval '26 hours'
FROM (
  SELECT u.user_id, least(
           (SELECT min(created_at) FROM core.submissions s WHERE s.user_id = u.user_id),
           (SELECT min(created_at) FROM core.duels d WHERE u.user_id IN (d.challenger_id, d.opponent_id))) AS first_at
  FROM seed_uid u WHERE u.is_new
) e
WHERE usr.id = e.user_id AND e.first_at IS NOT NULL AND usr.created_at > e.first_at - interval '26 hours';

-- 6. Три прошедших сезона: заводятся, если их нет, и их итоги
-- пересчитываются так же, как seasons.closeSeason — очки задач, впервые
-- пройденных внутри месяца; места — по очкам, при равенстве по id.
CREATE TEMP TABLE seed_periods (period date) ON COMMIT DROP;
INSERT INTO seed_periods
SELECT (date_trunc('month', now()) - make_interval(months => m))::date FROM generate_series(1, 3) AS m;

INSERT INTO core.seasons (period) SELECT period FROM seed_periods ON CONFLICT (period) DO NOTHING;
INSERT INTO core.seasons (period) VALUES (date_trunc('month', now())::date) ON CONFLICT (period) DO NOTHING;

DELETE FROM core.season_standings st USING core.seasons s, seed_periods p
WHERE st.season_id = s.id AND s.period = p.period;

INSERT INTO core.season_standings (season_id, user_id, place, points, solved)
SELECT s.id, l.user_id,
       row_number() OVER (PARTITION BY s.id ORDER BY l.points DESC, l.user_id),
       l.points, l.solved
FROM seed_periods p
JOIN core.seasons s ON s.period = p.period
CROSS JOIN LATERAL (
  SELECT f.user_id, sum(pg_temp.seed_points(t.difficulty))::int AS points, count(*)::int AS solved
  FROM (SELECT user_id, task_id, min(created_at) AS first_passed
        FROM core.submissions WHERE status = 'passed' AND NOT dry_run
        GROUP BY user_id, task_id) f
  JOIN core.tasks t ON t.id = f.task_id
  WHERE f.first_passed >= p.period AND f.first_passed < p.period + interval '1 month'
  GROUP BY f.user_id
) l;

UPDATE core.seasons s
SET closed_at = coalesce(s.closed_at, p.period + interval '1 month' + interval '2 hours 17 minutes'),
    winner_id = (SELECT st.user_id FROM core.season_standings st WHERE st.season_id = s.id AND st.place = 1)
FROM seed_periods p
WHERE s.period = p.period;

-- 7. Снимок обеих лестниц на понедельник текущей недели — как
-- seasons.ensureWeekSnapshot: очки додзё и рейтинг Эло «как было» на
-- понедельник 00:00 UTC.
DELETE FROM core.ladder_snapshots WHERE week_start = date_trunc('week', now())::date;

INSERT INTO core.ladder_snapshots (ladder, week_start, user_id, place, points)
SELECT 'dojo', date_trunc('week', now())::date, l.user_id, row_number() OVER (ORDER BY l.points DESC, l.user_id), l.points
FROM (
  SELECT d.user_id, sum(pg_temp.seed_points(t.difficulty))::int AS points
  FROM (SELECT DISTINCT user_id, task_id FROM core.submissions
        WHERE status = 'passed' AND NOT dry_run AND created_at < date_trunc('week', now())) d
  JOIN core.tasks t ON t.id = d.task_id
  GROUP BY d.user_id
) l;

INSERT INTO core.ladder_snapshots (ladder, week_start, user_id, place, points)
SELECT 'elo', date_trunc('week', now())::date, r.user_id, row_number() OVER (ORDER BY r.rating DESC, r.user_id), r.rating
FROM (
  SELECT DISTINCT ON (user_id) user_id, rating FROM (
    SELECT challenger_id AS user_id, challenger_rating_after AS rating, finished_at, id FROM core.duels
    WHERE mode = 'ranked' AND challenger_rating_after IS NOT NULL AND finished_at < date_trunc('week', now())
    UNION ALL
    SELECT opponent_id, opponent_rating_after, finished_at, id FROM core.duels
    WHERE mode = 'ranked' AND opponent_rating_after IS NOT NULL AND finished_at < date_trunc('week', now())
  ) x
  ORDER BY user_id, finished_at DESC, id DESC
) r;

COMMIT;

SELECT u.nickname AS игрок, r.rating AS эло, dn.dan AS дан,
       (SELECT count(*) FROM core.duels d WHERE d.mode = 'ranked' AND d.status = 'finished' AND d.winner_id = u.id) AS побед,
       (SELECT count(*) FROM core.duels d WHERE d.mode = 'ranked' AND d.status = 'finished' AND u.id IN (d.challenger_id, d.opponent_id)
          AND d.winner_id <> u.id) AS поражений
FROM core.users u
JOIN core.duel_ratings r ON r.user_id = u.id
CROSS JOIN LATERAL (SELECT CASE WHEN r.rating >= 2000 THEN 7 WHEN r.rating >= 1800 THEN 6 WHEN r.rating >= 1600 THEN 5
                                WHEN r.rating >= 1450 THEN 4 WHEN r.rating >= 1300 THEN 3 WHEN r.rating >= 1200 THEN 2
                                WHEN r.rating >= 1100 THEN 1 END AS dan) dn
WHERE u.email LIKE '%@stackforge.test'
ORDER BY r.rating DESC;

SELECT to_char(s.period, 'YYYY-MM') AS сезон, w.nickname AS победитель,
       (SELECT count(*) FROM core.season_standings st WHERE st.season_id = s.id) AS участников
FROM core.seasons s LEFT JOIN core.users w ON w.id = s.winner_id
WHERE s.closed_at IS NOT NULL
ORDER BY s.period DESC
LIMIT 3;
