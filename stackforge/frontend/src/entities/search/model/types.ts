export interface SearchCourse {
  id: number;
  title: string;
  type: "code_judge" | "ssh_sandbox";
  state: "draft" | "live" | "archived";
}

export interface SearchTask {
  id: number;
  title: string;
  type: "code_judge" | "ssh_sandbox";
  course_id?: number;
}

export interface SearchResults {
  courses: SearchCourse[];
  tasks: SearchTask[];
}
