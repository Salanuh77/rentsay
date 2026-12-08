Feature: Understand the published areas covering a rental
  Scenario: A rental belongs to overlapping Census geographies
    Given two distinct landlords named Cedar Homes manage homes in different states
    And published state and place polygons cover the Maryland rental point
    When I look up the Maryland rental's Census areas
    Then both overlapping areas retain their own GEOID and publisher vintage
