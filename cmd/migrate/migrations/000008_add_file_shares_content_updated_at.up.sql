-- content_updated_at — версия содержимого файла, а не «время любой правки».
-- Из неё считаются ModTime и ETag превью, поэтому она обязана меняться ровно
-- тогда, когда меняются байты: переименование и перенос в каталог её не
-- трогают. Отсюда и имя — обычный updated_at провоцировал бы бампать её
-- на любом UPDATE, что сбрасывало бы кеш превью без причины.
--
-- Колонка nullable: SQLite не разрешает DEFAULT CURRENT_TIMESTAMP в
-- ALTER TABLE ADD COLUMN, а пересоздавать таблицу ради этого не стоит.
-- Существующие строки заполняем created_at — до появления правки содержимого
-- оно и было временем последней записи байтов.
ALTER TABLE file_shares ADD COLUMN content_updated_at DATETIME;

UPDATE file_shares SET content_updated_at = created_at WHERE content_updated_at IS NULL;
