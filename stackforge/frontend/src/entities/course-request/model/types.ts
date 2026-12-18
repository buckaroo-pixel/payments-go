export type CourseRequestState = "new" | "in_progress" | "closed";

export interface CourseRequest {
  id: number;
  group_id: number;
  group_name: string;
  course_id: number;
  course_title: string;
  author: string;
  body: string;
  state: CourseRequestState;
  claimed_by?: string;
  created_at: string;
}

export const courseRequestStateLabel: Record<CourseRequestState, string> = {
  new: "новая",
  in_progress: "в работе",
  closed: "закрыта",
};
