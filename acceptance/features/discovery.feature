Feature: Discover a documented landlord before renting
  Background:
    Given two distinct landlords named Cedar Homes manage homes in different states

  Scenario Outline: Find the responsible landlord by property details
    When I search for "<query>" in "MD"
    Then the results contain only the Maryland landlord

    Examples:
      | query            |
      | 110 Juniper Lane |
      | Baltimore        |
      | 21201            |
      | Cedar Homes      |

  Scenario: Same display name does not combine portfolios
    When I search for "Cedar Homes" nationwide
    Then both distinct landlord identifiers appear
    And each directory row identifies its own documented rental address and coordinates for imagery

  Scenario: A former management relationship does not provide a current rental image
    Given the Maryland management relationship has ended
    When I search for "Cedar Homes" in "MD"
    Then the results contain only the Maryland landlord
    And its directory row has no current representative rental

  Scenario: Geographic radius restricts results to nearby properties
    When I search within 3 km of the Maryland property
    Then the results contain only the Maryland landlord

  Scenario: Missing geographic coverage returns an empty result
    When I search for "Cedar Homes" in "AK"
    Then the results contain no landlords

  Scenario: Profile identifies the official evidence and role
    When I open the Maryland landlord profile
    Then the Maryland address identifies the official source and management role
    And the unrated profile has zero reviews and no average

  Scenario: Coverage distinguishes upstream rows from indexed records
    When I open the coverage directory
    Then the Maryland source has 20 upstream rows and 1 indexed record

  Scenario: A continuation token is useful for seeing another matching entity
    When I page through both same-name landlords one at a time
    Then each of the two identifiers appears once
