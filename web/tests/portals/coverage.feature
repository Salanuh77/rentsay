Feature: Find the housing program that serves a rental search
  Scenario Outline: A renter can identify the program's geographic reach before applying
    Given I am looking for rental openings in "<state>"
    When I look up "<portal>"
    Then the program covers "<area>"
    And the program links to "<destination>"

    Examples:
      | state | portal                               | area                                         | destination                                    |
      | MA    | Housing Navigator Massachusetts      | Statewide                                    | https://search.housingnavigatorma.org/         |
      | MA    | CHAMP                                | Statewide                                    | https://housingapplication.mass.gov/           |
      | MA    | Boston Metrolist                      | Greater Boston                               | https://www.boston.gov/metrolist/search        |
      | NY    | NYC Housing Connect                   | New York City’s five boroughs                | https://housingconnect.nyc.gov/PublicWeb/      |
      | CA    | DAHLIA San Francisco Housing Portal   | San Francisco                                | https://housing.sfgov.org/listings/for-rent    |
      | NY    | New York State housing lotteries      | Statewide                                    | https://hcr.ny.gov/lotteries                   |
      | NJ    | New Jersey Housing Resource Center    | Statewide                                    | https://www.nj.gov/njhrc/find-housing/         |
      | RI    | Rhode Island Centralized Wait List    | Participating Rhode Island housing authorities | https://www.rihousing.com/renters/voucher-programs/ |
