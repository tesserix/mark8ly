UPDATE supported_countries SET shipping_carriers = array_remove(shipping_carriers, 'shippit') WHERE country_code = 'AU';
DROP TABLE shippit_commands;
DROP TABLE shipping_connection_grants;
DROP INDEX shippit_remote_identity;
