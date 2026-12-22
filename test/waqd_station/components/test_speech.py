from types import SimpleNamespace
from unittest.mock import Mock, call

import pytest

from waqd_station.components import speech
from waqd_station.components.speech import TextToSpeach


@pytest.fixture
def speech_dependencies(base_fixture, monkeypatch, tmp_path):
    sound = Mock(is_disabled=False)
    components = SimpleNamespace(sound=sound)
    network = Mock()
    network_factory = Mock(return_value=network)
    download = Mock()
    tts_factory = Mock(return_value=download)
    monkeypatch.setattr(speech, "Network", network_factory)
    monkeypatch.setattr(speech, "gTTS", tts_factory)
    monkeypatch.setattr(speech.waqd_station, "user_config_dir", tmp_path)

    tts = TextToSpeach(components, "en")
    tts._logger = Mock()
    return tts, sound, network_factory, tts_factory


def test_tts_parallel(speech_dependencies, tmp_path):
    tts, sound, network_factory, tts_factory = speech_dependencies
    tts.say("Text1")
    first_thread = tts._tts_thread
    try:
        tts.say("Text2")
        tts.wait_for_tts()
    finally:
        first_thread.join(timeout=5)
        tts._tts_thread.join(timeout=5)

    assert not first_thread.is_alive()
    assert not tts._tts_thread.is_alive()
    assert first_thread is not tts._tts_thread
    assert "TTS" in tts._tts_thread.name
    tts_factory.assert_has_calls(
        [call("Text1", lang="en"), call("Text2", lang="en")], any_order=True
    )
    audio_files = [tmp_path / "tts" / f"Text{index}_en.mp3" for index in (1, 2)]
    assert network_factory.return_value.wait_for_internet.call_count == 2
    tts_factory.return_value.save.assert_has_calls(
        [call(audio_file) for audio_file in audio_files], any_order=True
    )
    sound.play.assert_has_calls(
        [call(audio_file) for audio_file in audio_files], any_order=True
    )
    assert sound.play.call_count == 2
    tts._logger.warning.assert_not_called()


def test_on_sound_disabled(speech_dependencies):
    tts, sound, network_factory, tts_factory = speech_dependencies
    sound.is_disabled = True
    initial_thread = tts._tts_thread

    tts.say("Text1", "en")
    tts.wait_for_tts()

    assert tts._tts_thread is initial_thread
    assert not tts._tts_thread.is_alive()
    network_factory.assert_not_called()
    tts_factory.assert_not_called()
    sound.play.assert_not_called()
    tts._logger.warning.assert_not_called()
