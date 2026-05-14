package garmin

import "fmt"

type Activity struct {
	ActivityID     int64            `json:"activityId"`
	ActivityName   string           `json:"activityName"`
	StartTimeLocal string           `json:"startTimeLocal"`
	ActivityType   ActivityTypeInfo `json:"activityType"`
}

type ActivityTypeInfo struct {
	TypeID  int    `json:"typeId"`
	TypeKey string `json:"typeKey"`
}

type ActivityType string

const (
	ActivityTypeCycling ActivityType = "cycling"
	ActivityTypeRunning ActivityType = "running"
	ActivityTypeWalking ActivityType = "walking"
)

type GarminConnectHttpError struct {
	Status int
}

func (e *GarminConnectHttpError) Error() string {
	return fmt.Sprintf("garmin connect HTTP error: status %d", e.Status)
}

type GarminConnectConnectionError struct {
	Err error
}

func (e *GarminConnectConnectionError) Error() string {
	return fmt.Sprintf("garmin connect connection error: %v", e.Err)
}

type GarminConnectTooManyRequestsError struct {
	Status int
}

func (e *GarminConnectTooManyRequestsError) Error() string {
	return fmt.Sprintf("garmin connect rate limit exceeded: status %d", e.Status)
}

type GarminConnectAuthenticationError struct {
	Msg string
}

func (e *GarminConnectAuthenticationError) Error() string {
	return fmt.Sprintf("garmin connect authentication error: %s", e.Msg)
}
