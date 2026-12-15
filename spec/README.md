# API specs

One file per route group (a few files cover a small group of routes): the route, who may call it, every error it can return
and the flow step by step, checked against the Go code. Keep a spec in the
same change as the handler, service or repository it describes. Every route
in `main.go` has a file here.

| File | Endpoint |
|---|---|
| [auth-supabase.txt](auth-supabase.txt) | Supabase authentication and GET /api/auth/session |
| [calendar-apple.txt](calendar-apple.txt) | POST /api/calendar/apple/connect   (connect Apple Calendar with an app-specific password) |
| [calendar-busy.txt](calendar-busy.txt) | GET /api/calendar/busy   (busy times from connected calendars) |
| [integrations.txt](integrations.txt) | GET /api/integration, POST .../:provider/start, GET .../:provider/callback, POST .../:provider/disconnect   (Zoom, Teams, Stripe) |
| [profile-photo.txt](profile-photo.txt) | POST /api/me/profile/photo   (upload a profile photo) |
| [profile-photo-delete.txt](profile-photo-delete.txt) | POST /api/me/profile/photo/delete   (remove a profile photo) |
| [health.txt](health.txt) | GET /liveness, /readiness, /health   (probes) |
| [event-type-list.txt](event-type-list.txt) | GET /api/event-type   (the signed-in user's links) |
| [stripe-webhook.txt](stripe-webhook.txt) | POST /api/stripe/webhook   (Stripe Connect events for booking payments) |
| [event-type-create.txt](event-type-create.txt) | POST /api/event-type   (create a link) |
| [event-type-update.txt](event-type-update.txt) | POST /api/event-type/:id/update   (edit a link) |
| [event-type-hidden.txt](event-type-hidden.txt) | POST /api/event-type/:id/hidden   (turn a link on or off for guests) |
| [event-type-duplicate.txt](event-type-duplicate.txt) | POST /api/event-type/:id/duplicate   (copy a link) |
| [event-type-delete.txt](event-type-delete.txt) | POST /api/event-type/:id/delete   (delete a link) |
| [event-type-checkout-image.txt](event-type-checkout-image.txt) | POST /api/event-type/checkout-image   (upload a checkout image) |
| [schedule-list.txt](schedule-list.txt) | GET /api/schedule   (the signed-in user's availability schedules) |
| [schedule-create.txt](schedule-create.txt) | POST /api/schedule   (create a schedule) |
| [schedule-update.txt](schedule-update.txt) | POST /api/schedule/:id   (save a schedule) |
| [schedule-default.txt](schedule-default.txt) | POST /api/schedule/:id/default   (make a schedule the default) |
| [schedule-duplicate.txt](schedule-duplicate.txt) | POST /api/schedule/:id/duplicate   (copy a schedule) |
| [schedule-delete.txt](schedule-delete.txt) | POST /api/schedule/:id/delete   (delete a schedule) |
| [time-off-list.txt](time-off-list.txt) | GET /api/time-off   (the signed-in user's time off and blocked holidays) |
| [time-off-create.txt](time-off-create.txt) | POST /api/time-off   (add a time off entry) |
| [time-off-update.txt](time-off-update.txt) | POST /api/time-off/:id   (edit a time off entry) |
| [time-off-delete.txt](time-off-delete.txt) | POST /api/time-off/:id/delete   (delete a time off entry) |
| [time-off-holidays.txt](time-off-holidays.txt) | POST /api/time-off/holidays   (replace the blocked holidays of one country) |
| [pass.txt](pass.txt) | /api/offer, /api/pass, /api/public/pass/:code, offers and buy routes   (packages, memberships) |
| [payment-history.txt](payment-history.txt) | GET /api/payment   (the host's payments, refunds and amounts owed) |
| [reminders.txt](reminders.txt) | the cron/ program   (24 hour and 1 hour reminders, no HTTP route) |
| [booking-list.txt](booking-list.txt) | GET /api/booking   (bookings by tab, paged) |
| [booking-range.txt](booking-range.txt) | GET /api/booking/range   (bookings for the calendar view) |
| [booking-cancel.txt](booking-cancel.txt) | POST /api/booking/:id/cancel   (host cancels a booking) |
| [booking-confirm.txt](booking-confirm.txt) | POST /api/booking/:id/confirm, /decline   (answer an unconfirmed booking) |
| [public-booking-detail.txt](public-booking-detail.txt) | GET /api/public/booking/:uid   (the guest's manage-booking page) |
| [public-booking-cancel.txt](public-booking-cancel.txt) | POST /api/public/booking/:uid/cancel   (the guest cancels a booking) |
| [public-user-profile.txt](public-user-profile.txt) | GET /api/public/user/:handle   (a person's public booking page) |
| [public-user-link.txt](public-user-link.txt) | GET /api/public/user/:handle/link/:link   (one personal booking link) |
| [public-user-slots.txt](public-user-slots.txt) | GET /api/public/user/:handle/link/:link/slots   (free start times) |
| [public-user-occurrences.txt](public-user-occurrences.txt) | GET /api/public/user/:handle/link/:link/occurrences   (check a weekly series) |
| [public-user-book.txt](public-user-book.txt) | POST /api/public/user/:handle/link/:link/book   (a guest books a personal link) |
| [calendar-overview.txt](calendar-overview.txt) | Calendar app contract (Google, Outlook, Apple): config, storage, reconnect/1019, Busy/AddBookingEvents, Google Meet |
| [calendar-list.txt](calendar-list.txt) | GET /api/calendar   (the signed-in user's calendar connections) |
| [calendar-start.txt](calendar-start.txt) | POST /api/calendar/:provider/start   (begin connecting Google or Outlook Calendar; returns {url}) |
| [calendar-callback.txt](calendar-callback.txt) | GET /api/calendar/:provider/callback   (finish connecting; redirects to the app) |
| [calendar-calendars.txt](calendar-calendars.txt) | POST /api/calendar/:provider/calendars   (choose conflict calendars and the destination) |
| [calendar-refresh.txt](calendar-refresh.txt) | POST /api/calendar/:provider/refresh   (re-read the calendar list) |
| [calendar-disconnect.txt](calendar-disconnect.txt) | POST /api/calendar/:provider/disconnect   (remove a calendar connection) |
| [insights-bookings.txt](insights-bookings.txt) | GET /api/insights/bookings   (Insights, Bookings tab) |
| [user-onboarding.txt](user-onboarding.txt) | POST /api/me/onboarding   (finish or skip the first-run setup) |
| [user-profile.txt](user-profile.txt) | GET /api/me/profile, POST /api/me/profile   (read or save your profile and time settings) |
| [user-delete.txt](user-delete.txt) | POST /api/me/delete   (delete your account) |
