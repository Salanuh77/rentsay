-- The text SP-GiST operator class supports literal prefix searches with a bound parameter.
CREATE INDEX property_address_prefix ON properties USING spgist(lower(address));
