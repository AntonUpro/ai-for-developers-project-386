import "@typespec/http";
import "@typespec/openapi3";

using TypeSpec.Http;

@service(#{ title: "Calendar Booking API" })
namespace CalendarBooking;

model Health {
  status: string;
}

@route("/health")
@get
op health(): Health;
