/** Accepts every task without contacting Google or needing credentials. */
export const fakeCloudTasksClient = {
  queuePath: (project: string, location: string, queue: string) =>
    `projects/${project}/locations/${location}/queues/${queue}`,
  createTask: () => Promise.resolve([{}]),
};
