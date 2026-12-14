import "@typespec/http";
import "@typespec/openapi3";

using TypeSpec.Http;

@service(#{ title: "Calendar Booking API" })
namespace CalendarBooking;

model Health {
  status: string;
}

model EventType {
  id: string;
  name: string;
  description: string | null;
  durationMinutes: int32;
}

model Slot {
  startAt: utcDateTime;
  endAt: utcDateTime;
}

model FieldError {
  field: string;
  message: string;
}

model ErrorResponse {
  code: string;
  message: string;
  fieldErrors?: FieldError[];
}

model CreateEventTypeRequest {
  @minLength(1)
  @maxLength(64)
  @pattern("^[a-z0-9]+(?:-[a-z0-9]+)*$")
  id: string;

  @minLength(1)
  @maxLength(100)
  name: string;

  @maxLength(1000)
  description?: string | null;

  @minValue(5)
  @maxValue(480)
  durationMinutes: int32;
}

@route("/health")
@get
op health(): Health;

@route("/event-types")
@get
op listEventTypes(): EventType[] | {
  @statusCode statusCode: 500;
  @body body: ErrorResponse;
};

@route("/event-types/{eventTypeId}/slots")
@get
op listSlots(@path eventTypeId: string): Slot[] | {
  @statusCode statusCode: 404;
  @body body: ErrorResponse;
} | {
  @statusCode statusCode: 500;
  @body body: ErrorResponse;
};

@route("/event-types")
@post
op createEventType(@body body: CreateEventTypeRequest): {
  @statusCode statusCode: 201;
  @body body: EventType;
} | {
  @statusCode statusCode: 400;
  @body body: ErrorResponse;
} | {
  @statusCode statusCode: 409;
  @body body: ErrorResponse;
} | {
  @statusCode statusCode: 500;
  @body body: ErrorResponse;
};
