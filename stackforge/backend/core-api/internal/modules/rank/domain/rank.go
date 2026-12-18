// Package domain — ранг додзё StackForge, две лестницы одной и той же
// системы бусидо:
//   - кю-лестница (1–10, тем ниже число, тем выше мастерство) — по очкам
//     додзё (уникальные пройденные задачи, см. ForPoints);
//   - дан-лестница (1–7 и выше, тем выше число, тем выше мастерство) — по
//     рейтингу Эло дуэлей, продолжение кю после вершины (1 кю), см.
//     DanForRating.
//
// Виртю — романизированное японское слово (Gi/Yu/Jin/Rei на кю, Makoto/
// Meiyo/Chugi на дане) латиницей, без кандзи и без перевода. Одно виртю
// покрывает несколько соседних ступеней — римская цифра (I/II/III)
// различает их внутри одной и той же добродетели; ступень, которая на
// добродетель одна (Rei на кю, Chugi на дане), — без цифры. Пояс намеренно
// не показываем — цвет пояса как отдельный визуальный индикатор был и
// остаётся убран (см. RankBadge), различие ступеней несёт сама цифра.
package domain

// Level — одна ступень кю-лестницы.
type Level struct {
	Kyu       int
	Threshold int // минимум очков додзё для этой ступени
	Virtue    string
}

// ladder отсортирован от лучшего кю (1) к худшему (10) — ForPoints находит
// первый уровень, чей порог пользователь уже преодолел. Пороги считаются в
// очках додзё (сумма Difficulty.Points по всем пройденным задачам, не в
// штуках задач) — например, easy=2/medium=5/hard=10/expert=20, поэтому даже
// нижние ступени требуют не одну-две лёгкие задачи, а заметного объёма
// практики; 1 кю — уже устойчивый, долгий путь, а не пара вечеров.
var ladder = []Level{
	{Kyu: 1, Threshold: 620, Virtue: "Rei"},
	{Kyu: 2, Threshold: 460, Virtue: "Jin III"},
	{Kyu: 3, Threshold: 330, Virtue: "Jin II"},
	{Kyu: 4, Threshold: 230, Virtue: "Jin I"},
	{Kyu: 5, Threshold: 150, Virtue: "Yu III"},
	{Kyu: 6, Threshold: 90, Virtue: "Yu II"},
	{Kyu: 7, Threshold: 50, Virtue: "Yu I"},
	{Kyu: 8, Threshold: 25, Virtue: "Gi III"},
	{Kyu: 9, Threshold: 10, Virtue: "Gi II"},
	{Kyu: 10, Threshold: 0, Virtue: "Gi I"},
}

// Rank — ранг конкретного пользователя на текущий момент.
type Rank struct {
	Points int
	Level
	// NextThreshold — очков додзё нужно для следующего кю; 0, если уже на
	// вершине лестницы (1 кю — дальше только дан).
	NextThreshold int
}

// ForPoints — чистая функция без обращений к БД: лестница целиком в памяти,
// доменная логика "сколько очков → какой ранг" не размазана по application.
func ForPoints(points int) Rank {
	for i, lvl := range ladder {
		if points >= lvl.Threshold {
			next := 0
			if i > 0 {
				next = ladder[i-1].Threshold
			}
			return Rank{Points: points, Level: lvl, NextThreshold: next}
		}
	}
	// Недостижимо: последний уровень лестницы имеет Threshold: 0.
	return Rank{Points: points, Level: ladder[len(ladder)-1]}
}

// DanLevel — одна ступень дан-лестницы.
type DanLevel struct {
	Dan       int
	Threshold int // минимальный рейтинг Эло для этой ступени
	Virtue    string
}

// danLadder отсортирован от лучшего дана (7) к худшему (1) — тот же приём,
// что и в ladder. Пороги ориентировочные (дуэли только запущены, реальной
// статистики рейтингов ещё нет) — подобраны по аналогии с кю: шаг растёт
// по мере приближения к вершине, чтобы каждый следующий дан требовал не
// одной удачной серии побед, а устойчиво высокого рейтинга. Пересмотреть,
// когда накопится история дуэлей.
var danLadder = []DanLevel{
	{Dan: 7, Threshold: 2000, Virtue: "Chugi"},
	{Dan: 6, Threshold: 1800, Virtue: "Meiyo III"},
	{Dan: 5, Threshold: 1600, Virtue: "Meiyo II"},
	{Dan: 4, Threshold: 1450, Virtue: "Meiyo I"},
	{Dan: 3, Threshold: 1300, Virtue: "Makoto III"},
	{Dan: 2, Threshold: 1200, Virtue: "Makoto II"},
	{Dan: 1, Threshold: 1100, Virtue: "Makoto I"},
}

// Dan — дан-ранг пользователя по рейтингу дуэлей.
type Dan struct {
	Rating int
	DanLevel
	// NextThreshold — рейтинг Эло нужен для следующего дана; 0, если уже на
	// вершине лестницы.
	NextThreshold int
}

// DanForRating — как ForPoints, но по рейтингу Эло дуэлей, и не всегда есть:
// ниже первого дана (rating меньше 1100, включая стартовый рейтинг 1000 у
// того, кто ещё не сыграл ни одной рейтинговой дуэли) дан ещё не получен —
// ok=false, показывается только кю.
func DanForRating(rating int) (dan Dan, ok bool) {
	for i, lvl := range danLadder {
		if rating >= lvl.Threshold {
			next := 0
			if i > 0 {
				next = danLadder[i-1].Threshold
			}
			return Dan{Rating: rating, DanLevel: lvl, NextThreshold: next}, true
		}
	}
	return Dan{}, false
}

// Available сообщает, входит ли задача с данным тиром (см. tasks,
// kyu_tier/dan_tier) в "доступное по уровню" для пользователя с рангом
// (userKyu, userDan). Кю и дан — независимые оси (кю от очков додзё, дан от
// рейтинга дуэлей), дан ничего не открывает сам по себе:
//   - kyu-tier задача доступна при taskKyuTier >= userKyu (кю считается
//     вниз, 10 → 1 — чем меньше число, тем ближе к вершине);
//   - dan-tier задача доступна, только когда кю-лестница пройдена целиком
//     (userKyu == 1) И дан уже получен, и то по своей ступени
//     (taskDanTier <= userDan) — не вся экспертная лестница разом.
//
// Только для витрины (процент прогресса по ветке, фильтр "по твоему
// уровню") — каталог задач эта функция не гейтит, dan-tier задачи всегда
// видны и решаемы.
func Available(userKyu int, userDan *int, taskKyuTier, taskDanTier *int) bool {
	if taskKyuTier != nil {
		return *taskKyuTier >= userKyu
	}
	if taskDanTier == nil {
		return false
	}
	if userKyu != 1 || userDan == nil {
		return false
	}
	return *taskDanTier <= *userDan
}

// unreachableDistance — дистанция дановской задачи для пользователя без
// дана: не 0 (это было бы "прямо на уровне"), достаточно большое число,
// чтобы такие задачи всегда уходили в конец сортировки "по твоему уровню"
// после любой кю-задачи (кю-дистанция не превышает 9).
const unreachableDistance = 1 << 30

// LevelDistance — насколько задача близка к "твоему уровню", для сортировки
// "по твоему уровню" (см. Available — тот же предикат стоит за отсечкой
// "доступно/нет", эта функция только про порядок внутри каждой группы). Кю и
// дан не сравниваются напрямую — разные оси, см. package doc у Available.
func LevelDistance(userKyu int, userDan *int, taskKyuTier, taskDanTier *int) int {
	if taskKyuTier != nil {
		d := *taskKyuTier - userKyu
		if d < 0 {
			return -d
		}
		return d
	}
	if taskDanTier == nil || userDan == nil {
		return unreachableDistance
	}
	d := *taskDanTier - *userDan
	if d < 0 {
		return -d
	}
	return d
}
