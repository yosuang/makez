package api

import "github.com/makez-dev/makez/internal/store"

func taskResponseDTO(t store.Task) TaskResponse {
	v := TaskResponse{ID: t.ID, WorkspaceID: t.WorkspaceID, Prompt: t.Prompt, Config: t.Config, AgentID: t.AgentID, AgentVersion: t.AgentVersion, ProfileID: t.ProfileID, ProfileVersion: t.ProfileVersion, State: t.State, Reason: t.Reason, Deadline: t.Deadline, CancelRequested: t.CancelRequested, CreatedAt: t.CreatedAt, DispatchError: t.DispatchError}
	if r := t.Run; r != nil {
		v.Run = &RunResponse{ID: r.ID, TaskID: r.TaskID, State: r.State, BackendID: r.BackendID, Sandbox: r.Sandbox, Process: r.Process, Cursor: r.Cursor, ObserverEpoch: r.ObserverEpoch, Exit: r.Exit, Cleanup: r.Cleanup, VerifiedStopped: r.VerifiedStopped}
	}
	return v
}

func taskResponses(tasks []store.Task) []TaskResponse {
	result := make([]TaskResponse, 0, len(tasks))
	for _, t := range tasks {
		result = append(result, taskResponseDTO(t))
	}
	return result
}

func artifactResponse(a store.Artifact) ArtifactResponse {
	return ArtifactResponse{ID: a.ID, RunID: a.RunID, Path: a.Path, SHA256: a.SHA256, MediaType: a.MediaType, Size: a.Size}
}
