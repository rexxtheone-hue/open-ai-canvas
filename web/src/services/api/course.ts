import { http } from "@/services/api/request";

export type CourseLesson = { number: number; url?: string; durationMs?: number };
export type Course = { owned: boolean; introUrl?: string; lessons: CourseLesson[] };
export type CourseVideoSlot = { slot: string; resourceId?: string; url?: string; size?: number; durationMs?: number; updatedAt?: string };

/** Studio「实战课」：没买的账号只有介绍视频，买了的账号有每堂课的播放地址。 */
export function getStudioCourse() {
    return http.get<{ course: Course }>("/studio/course");
}

export function listAdminCourseVideos() {
    return http.get<{ videos: CourseVideoSlot[] }>("/admin/studio/course-videos");
}

/** resourceId 留空是移除这个栏位的视频。 */
export function setAdminCourseVideo(slot: string, resourceId: string) {
    return http.put<{ saved: boolean }>(`/admin/studio/course-videos/${encodeURIComponent(slot)}`, { resourceId });
}
