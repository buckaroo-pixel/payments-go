export type CourseType = "code_judge" | "ssh_sandbox";

// CourseState — жизненный цикл курса (Волна 2, Блок 2). draft->live
// (публикация) необратима — live->draft не существует: то, что уже видели
// студенты, в черновик не возвращается. live->archived и archived->live
// оба разрешены — прогресс студентов считается из сабмитов, не от
// состояния курса, возврат из архива ничего не ломает.
export type CourseState = "draft" | "live" | "archived";

export const courseStateLabel: Record<CourseState, string> = {
  draft: "черновик",
  live: "идёт",
  archived: "архив",
};

// CourseAudience — для кого курс: university — курс вуза (потоки, преподаватель,
// доступ по приглашению); platform — наш курс для самостоятельного обучения
// (без потока и преподавателя, свой темп, продаётся).
export type CourseAudience = "university" | "platform";

export const courseAudienceLabel: Record<CourseAudience, string> = {
  university: "Курс вуза",
  platform: "Самостоятельное обучение",
};

// EnrollMode — что зритель может сделать с курсом (считает сервер): уже записан,
// записаться одной кнопкой (бесплатный платформенный), купить (платный, приём
// оплаты подключён), платный без оплаты на платформе (доступ выдаёт администратор), по приглашению (курс вуза), закрыт (архив).
export type EnrollMode = "enrolled" | "open" | "buy" | "paid" | "invite" | "closed";

const priceFormat = new Intl.NumberFormat("ru-RU");

// formatPrice — «Бесплатно» или «4 900 ₽».
export function formatPrice(priceRub: number): string {
  return priceRub > 0 ? `${priceFormat.format(priceRub)} ₽` : "Бесплатно";
}

export interface Course {
  id: number;
  slug: string;
  title: string;
  description: string;
  // highlights — короткие пункты для карточки витрины (до 6, каждый до 120 символов).
  highlights: string[];
  type: CourseType;
  state: CourseState;
  audience: CourseAudience;
  // Цена платформенного курса в рублях; 0 — бесплатный.
  price_rub: number;
  created_at: string;
  updated_at: string;
}

export const courseTypeLabel: Record<CourseType, string> = {
  code_judge: "Автопроверка кода",
  ssh_sandbox: "SSH-песочница",
};

// CourseCatalogItem — карточка витрины «Курсы» (GET /courses/catalog):
// курс, объём содержимого и место зрителя в нём. progress — только у
// записанного; can_open — записан, или преподаватель/админ. Порядок
// карточек — серверный: проходимые, пройденные, остальные, архив.
export interface CourseCatalogItem {
  id: number;
  slug: string;
  title: string;
  description: string;
  highlights: string[];
  type: CourseType;
  state: CourseState;
  audience: CourseAudience;
  price_rub: number;
  enroll_mode: EnrollMode;
  // Оценки студентов — только у платформенных курсов с отзывами.
  rating_average?: number;
  rating_count?: number;
  lessons_count: number;
  tasks_count: number;
  enrolled: boolean;
  progress?: number;
  can_open: boolean;
  // students_count — сколько записано на курс.
  students_count: number;
  // next_lesson — урок, с которого продолжать (есть только у записанного, не прошедшего курс).
  next_lesson?: { id: number; title: string };
}

// AdminCourseOverview — строка рабочего стола "Курсы" (см. backend,
// handleAdminCoursesOverview).
export interface AdminCourseOverview {
  id: number;
  title: string;
  type: CourseType;
  state: CourseState;
  audience: CourseAudience;
  price_rub: number;
  streams: string[];
  lessons_count: number;
  tasks_count: number;
  updated_at: string;
}

// Границы хайлайтов — те же, что на сервере (coursesdomain.NormalizeHighlights).
export const MAX_HIGHLIGHTS = 6;
export const MAX_HIGHLIGHT_LENGTH = 120;

// PublicCourse — карточка публичной витрины для гостя (GET /public/courses): живой
// платформенный курс без данных зрителя.
export interface PublicCourse {
  slug: string;
  title: string;
  description: string;
  highlights: string[];
  type: CourseType;
  price_rub: number;
  lessons_count: number;
  tasks_count: number;
  students_count: number;
  // purchasable — платный курс можно купить на платформе; иначе доступ выдаёт администратор.
  purchasable: boolean;
  rating_average?: number;
  rating_count?: number;
}

export interface PublicLesson {
  title: string;
  tasks_count: number;
}

// PublicSection — раздел программы (title пуст у уроков без раздела).
export interface PublicSection {
  title: string;
  lessons: PublicLesson[];
}

export interface PublicReview {
  // author — «Алиса И.»: полное имя студента посторонним не показывается.
  author: string;
  rating: number;
  body: string;
  created_at: string;
}

// PublicCourseDetail — страница курса для гостя (GET /public/courses/{slug}).
export interface PublicCourseDetail extends PublicCourse {
  // course_id — для перехода в приложение (/courses/{id}) после входа.
  course_id: number;
  sections: PublicSection[];
  reviews: PublicReview[];
}
