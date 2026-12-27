package posse

// Shared test helper for ADR 0103's Route (labelroute.go, bead
// ranger-base-c9a6b). SHARED — no build line — because the tests that need
// it are spread over all three arms (bdnodaemon_test.go is arm 3,
// listreadyfakes_qa_test.go arm 2, wallwatch_test.go arm 1).

// testRoute is a Route over a label that routes NOTHING, for a test whose
// subject is the query and not the label — "does OpenLabeledAny drop closed
// rows", "does this fake see a `--label-any`". Those tests used to pass a
// bare `"question"` or `"bug"`, which a Route-taking signature no longer
// accepts, and registering a route for them would put a label nothing routes
// on into the refusal's table.
//
// IT IS A TEST FILE AND THAT IS THE POINT, not a hole in D2. D3's pin reds
// on a `Route` composite literal outside labelroute.go and type-checks every
// NON-TEST file of this package (ADR 0103 D3(b)) — so a production reader
// cannot mint one, and a test may, exactly as a test may plant a malformed
// freeze file that nothing posse writes could produce. A test that wants a
// REGISTERED route uses the real one (VerifyLabel, CIRedLabel, …), which is
// what every test about routing does.
func testRoute(label string) Route { return Route{label: label, why: "a test's label"} }
