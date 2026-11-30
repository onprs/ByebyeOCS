-- 题库查询记录新增音频附件计数，原音频字节流不落库。
ALTER TABLE public.question_queries
    ADD COLUMN audio_count integer NOT NULL DEFAULT 0 CHECK (audio_count >= 0);
