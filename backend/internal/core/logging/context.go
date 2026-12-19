package logging

import (
	"go.uber.org/zap"
)

type LogField string

const (
	ResourceUID       LogField = "resource_uid"
	ResourceKind      LogField = "resource_kind"
	ResourceName      LogField = "resource_name"
	ResourceNamespace LogField = "resource_namespace"
	ClientID          LogField = "client_id"
	Error             LogField = "error"
)

type PhiLogger struct {
	*zap.SugaredLogger
}

// WithField adds a field to the logger
func (l *PhiLogger) WithField(key string, value interface{}) *PhiLogger {
	return &PhiLogger{
		SugaredLogger: l.SugaredLogger.With(key, value),
	}
}

// WithFields adds multiple fields to the logger
func (l *PhiLogger) WithFields(fields map[string]interface{}) *PhiLogger {
	args := make([]interface{}, 0, len(fields)*2)
	for k, v := range fields {
		args = append(args, k, v)
	}
	return &PhiLogger{
		SugaredLogger: l.SugaredLogger.With(args...),
	}
}

// WithError adds an error field to the logger
func (l *PhiLogger) WithError(err error) *PhiLogger {
	if err == nil {
		return l
	}
	return &PhiLogger{
		SugaredLogger: l.SugaredLogger.With(string(Error), err.Error()),
	}
}

// WithResource adds resource information to the logger
func (l *PhiLogger) WithResource(kind, name, namespace, uid string) *PhiLogger {
	return &PhiLogger{
		SugaredLogger: l.SugaredLogger.With(
			string(ResourceKind), kind,
			string(ResourceName), name,
			string(ResourceNamespace), namespace,
			string(ResourceUID), uid,
		),
	}
}

// WithClient adds client information to the logger
func (l *PhiLogger) WithClient(clientID string) *PhiLogger {
	return &PhiLogger{
		SugaredLogger: l.SugaredLogger.With(string(ClientID), clientID),
	}
}

func Logger() *PhiLogger {
	return &PhiLogger{SugaredLogger: getLogger()}
}
